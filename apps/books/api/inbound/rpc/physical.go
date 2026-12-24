package rpc

import (
	"context"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/books/api/inbound/protomap"
	"tools.xdoubleu.com/apps/books/api/internal/domain"
	booksv1 "tools.xdoubleu.com/gen/books/v1"
	shareddomain "tools.xdoubleu.com/internal/domain"
	"tools.xdoubleu.com/internal/kit/constants"
	"tools.xdoubleu.com/internal/kit/contexttools"
)

// GetPhysicalCopy returns the details of the user's physical copy.
func (h *Handler) GetPhysicalCopy(
	ctx context.Context,
	req *booksv1.GetPhysicalCopyRequest,
) (*booksv1.GetPhysicalCopyResponse, error) {
	userID, bookID, err := physicalCopyCaller(ctx, req.BookId)
	if err != nil {
		return nil, err
	}
	view, err := h.services.Physical.Copy(ctx, userID, bookID)
	if err != nil {
		return nil, mapError(err)
	}
	out := &booksv1.GetPhysicalCopyResponse{
		Copy:          physicalCopyToProto(view.Copy),
		Syncable:      view.Syncable,
		HasPrintPages: view.HasPrintPages,
		Chapters:      make([]*booksv1.PhysicalChapter, 0, len(view.Chapters)),
	}
	for _, ch := range view.Chapters {
		out.Chapters = append(out.Chapters, &booksv1.PhysicalChapter{
			Title: ch.Title, Position: protomap.ReadingPositionToProto(ch.Position),
		})
	}
	return out, nil
}

// UpdatePhysicalCopy stores the details of the user's physical copy.
func (h *Handler) UpdatePhysicalCopy(
	ctx context.Context,
	req *booksv1.UpdatePhysicalCopyRequest,
) (*booksv1.UpdatePhysicalCopyResponse, error) {
	userID, bookID, err := physicalCopyCaller(ctx, req.BookId)
	if err != nil {
		return nil, err
	}
	c := domain.PhysicalCopy{
		PageCount:     int(req.GetCopy().GetPageCount()),
		TextStartPage: int(req.GetCopy().GetTextStartPage()),
		Anchors:       nil,
		Syncable:      false,
	}
	for _, a := range req.GetCopy().GetAnchors() {
		c.Anchors = append(c.Anchors, domain.PhysicalAnchor{
			Page:   int(a.GetPage()),
			Href:   a.GetPosition().GetHref(),
			Offset: int(a.GetPosition().GetOffset()),
		})
	}
	if err = h.services.Physical.UpdateCopy(ctx, userID, bookID, c); err != nil {
		return nil, mapError(err)
	}
	return &booksv1.UpdatePhysicalCopyResponse{}, nil
}

func physicalCopyCaller(
	ctx context.Context,
	rawBookID string,
) (string, uuid.UUID, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return "", uuid.Nil, connect.NewError(
			connect.CodeUnauthenticated, "unauthorized",
		)
	}
	bookID, err := uuid.Parse(rawBookID)
	if err != nil {
		return "", uuid.Nil, connect.NewError(
			connect.CodeInvalidArgument, "invalid book ID",
		)
	}
	return user.ID, bookID, nil
}

func physicalCopyToProto(c domain.PhysicalCopy) *booksv1.PhysicalCopy {
	out := &booksv1.PhysicalCopy{
		PageCount:     protomap.Int32FromInt(c.PageCount),
		TextStartPage: protomap.Int32FromInt(c.TextStartPage),
		Anchors:       make([]*booksv1.PhysicalAnchor, 0, len(c.Anchors)),
	}
	for _, a := range c.Anchors {
		out.Anchors = append(out.Anchors, &booksv1.PhysicalAnchor{
			Page: protomap.Int32FromInt(a.Page),
			Position: protomap.ReadingPositionToProto(domain.ReadingPosition{
				Href: a.Href, Offset: a.Offset, Page: 0,
			}),
		})
	}
	return out
}
