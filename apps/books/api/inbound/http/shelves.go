package http

import "context"

// Changed counts the books a change touched.
type Changed struct {
	Books uint32 `json:"books"`
}

func changedFrom(books uint32) Changed { return Changed{Books: books} }

type newName struct {
	Body struct {
		Name string `json:"name" maxLength:"200" minLength:"1"`
	}
}

type otherName struct {
	Named
	newName
}

func (h *Handler) addShelf(ctx context.Context, in *newName) (*struct{}, error) {
	return h.done(ctx, h.services.Books.CreateShelf(ctx, visitor(ctx), in.Body.Name))
}

func (h *Handler) renameShelf(
	ctx context.Context, in *otherName,
) (*answer[Changed], error) {
	return one(ctx, h, changedFrom)(h.services.Books.RenameShelf(
		ctx, visitor(ctx), in.Name, in.Body.Name))
}

type oldShelf struct {
	Named
	// The shelf its books go to.
	Target string `query:"target" required:"true" maxLength:"200"`
}

func (h *Handler) removeShelf(
	ctx context.Context, in *oldShelf,
) (*answer[Changed], error) {
	return one(ctx, h, changedFrom)(h.services.Books.DeleteShelf(
		ctx, visitor(ctx), in.Name, in.Target))
}

func (h *Handler) renameTag(
	ctx context.Context, in *otherName,
) (*answer[Changed], error) {
	return one(ctx, h, changedFrom)(h.services.Books.RenameTag(
		ctx, visitor(ctx), in.Name, in.Body.Name))
}

func (h *Handler) removeTag(ctx context.Context, in *Named) (*answer[Changed], error) {
	return one(ctx, h, changedFrom)(h.services.Books.DeleteTag(
		ctx, visitor(ctx), in.Name))
}
