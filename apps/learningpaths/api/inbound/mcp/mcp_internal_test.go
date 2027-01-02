//nolint:exhaustruct // sparse fixtures
package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/learningpaths/api/internal/domain"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/mcptools"
)

//nolint:exhaustruct // zero values are the point of these tests
func TestToModules_ExternalBookAndDue(t *testing.T) {
	//nolint:exhaustruct //fixture sets only the fields under test
	modules := toModules([]mcpModuleArg{{Items: []mcpItemArg{
		{Description: "owned"},
		{
			Description:  "unowned",
			Due:          "every day at 20:00",
			ExternalBook: &mcpExternalBookArg{Provider: "hardcover", ProviderID: "978"},
		},
		{Description: "partial", ExternalBook: &mcpExternalBookArg{Provider: "x"}},
	}}})

	items := modules[0].Items
	assert.Nil(t, items[0].ExternalBook)
	require.NotNil(t, items[1].ExternalBook)
	assert.Equal(t, "hardcover", items[1].ExternalBook.Provider)
	assert.Equal(t, "978", items[1].ExternalBook.ProviderID)
	assert.Equal(t, "every day at 20:00", items[1].Due)
	assert.Nil(t, items[2].ExternalBook)
	assert.Equal(t, 2, items[2].SortOrder)
}

//nolint:exhaustruct // zero values are the point of these tests
func TestToModules_LinkedBookIDAndQuiz(t *testing.T) {
	good := "6f0cc9f8-1c1b-4a3e-bf5f-1c8a0a5b0c11"
	bad := "not-a-uuid"
	//nolint:exhaustruct //fixture sets only the fields under test
	modules := toModules([]mcpModuleArg{{
		Items: []mcpItemArg{
			{Description: "a", LinkedBookID: &good},
			{Description: "b", LinkedBookID: &bad},
		},
		Quiz: []mcpQuizQuestionArg{{
			Prompt: "Q", Options: []string{"x"}, CorrectAnswerIndex: 1,
		}},
	}})

	require.NotNil(t, modules[0].Items[0].LinkedBookID)
	assert.Equal(t, good, modules[0].Items[0].LinkedBookID.String())
	assert.Nil(t, modules[0].Items[1].LinkedBookID)
	assert.Equal(t, 1, modules[0].Quiz[0].CorrectAnswerIndex)
}

//nolint:exhaustruct // zero values are the point of these tests
func TestToResources_OrderedByPosition(t *testing.T) {
	bookID := "6f0cc9f8-1c1b-4a3e-bf5f-1c8a0a5b0c11"
	feedID := "6f0cc9f8-1c1b-4a3e-bf5f-1c8a0a5b0c12"
	resources := toResources([]mcpResourceArg{
		{Text: "a", LinkedBookID: &bookID},
		{Text: "b", LinkedFeedItemID: &feedID},
	})
	assert.Equal(t, "b", resources[1].Text)
	assert.Equal(t, 1, resources[1].SortOrder)
	require.NotNil(t, resources[0].LinkedBookID)
	assert.Equal(t, bookID, resources[0].LinkedBookID.String())
	require.NotNil(t, resources[1].LinkedFeedItemID)
	assert.Equal(t, feedID, resources[1].LinkedFeedItemID.String())
}

//nolint:exhaustruct // zero values are the point of these tests
func TestTools_Unauthenticated(t *testing.T) {
	h := &tools{paths: nil}
	ctx := context.Background()

	_, err := h.mcpListPaths(ctx, mcpListPathsArgs{})
	require.Error(t, err)
	_, err = h.mcpGetPath(ctx, mcpPathIDArgs{ID: "x"})
	require.Error(t, err)
	_, err = h.mcpGetProgress(ctx, mcpPathIDArgs{ID: "x"})
	require.Error(t, err)
	_, err = h.mcpCreatePath(ctx, mcpCreatePathArgs{})
	require.Error(t, err)
	_, err = h.mcpUpdatePath(ctx, mcpUpdatePathArgs{})
	require.Error(t, err)
	_, err = h.mcpRecordProgress(ctx, mcpRecordProgressArgs{})
	require.Error(t, err)
}

// TestMCPAuthoringGuide_ResourceExistsAndReads: the guide is served as an MCP
// resource, and the write-tool descriptions embed its essentials for clients
// that only read tool metadata.
//
//nolint:exhaustruct // zero values are the point of these tests
func TestMCPAuthoringGuide_ResourceExistsAndReads(t *testing.T) {
	require.Contains(t, mcpCreatePathDescription, "confirm the full proposed tree")
	require.Contains(t, mcpCreatePathDescription, "modules")
	require.Contains(t, mcpUpdatePathDescription, "Wholesale-replaces")
	require.Contains(t, mcpUpdatePathDescription, "learningpaths_get_path")
	require.Contains(t, mcpRecordProgressDescription, "item_id")

	res, err := authoringGuideHandler(context.Background(),
		//nolint:exhaustruct // the handler ignores the request, so no fields needed
		&mcp.ReadResourceRequest{})
	require.NoError(t, err)
	require.Len(t, res.Contents, 1)
	c := res.Contents[0]
	assert.Equal(t, authoringGuideURI, c.URI)
	assert.Equal(t, authoringGuideMIME, c.MIMEType)
	assert.Contains(t, c.Text, "## Authoring workflow")
	assert.Contains(t, c.Text, "## Curation rubric")
	assert.Contains(t, c.Text, "learningpaths_create_path")
	assert.Contains(t, c.Text, "confirm the full proposed tree")
}

// TestMCPAuthoringGuide_RegisteredOnServer: registration doesn't panic
// (srv.AddResource panics on an invalid URI).
//
//nolint:exhaustruct // zero values are the point of these tests
func TestMCPAuthoringGuide_RegisteredOnServer(t *testing.T) {
	//nolint:exhaustruct // Name/Version identify the server; nothing else matters here
	srv := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
	require.NotPanics(t, func() {
		registerAuthoringGuideResource(
			mcptools.NewTools(srv, access.Of("learningpaths")).Users(),
		)
	})
}

//nolint:exhaustruct //fixture sets only the fields under test
func TestLearningPathFrom_MapsLinkedState(t *testing.T) {
	bookID, feedID := uuid.New(), uuid.New()
	lp := &domain.LearningPath{
		ID: uuid.New(),
		Modules: []domain.Module{{Items: []domain.Item{{
			LinkedBookID: &bookID,
			LinkedBook:   &domain.LinkedBook{Title: "B", ProgressPercent: 40},
		}}}},
		Resources: []domain.Resource{{
			LinkedFeedItemID: &feedID,
			LinkedFeedItem:   &domain.LinkedFeedItem{Title: "F", Read: true},
		}},
	}

	out := learningPathFrom(lp)
	item := out.Modules[0].Items[0]
	assert.Equal(t, bookID.String(), item.LinkedBookID)
	require.NotNil(t, item.LinkedBook)
	assert.Equal(t, 40, item.LinkedBook.ProgressPercent)
	res := out.Resources[0]
	assert.Equal(t, feedID.String(), res.LinkedFeedItemID)
	require.NotNil(t, res.LinkedFeedItem)
	assert.True(t, res.LinkedFeedItem.Read)
}

//nolint:exhaustruct //zero values are the point of this test
func TestLearningPathFrom_EmptyArraysEncodeAsArrays(t *testing.T) {
	out := learningPathFrom(&domain.LearningPath{})
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"modules":[]`)
	assert.Contains(t, string(raw), `"resources":[]`)
	assert.Contains(t, string(raw), `"reminder_schedules":{}`)

	listRaw, err := json.Marshal(ListLearningPathsResponse{
		LearningPaths: learningPathsFrom(nil),
	})
	require.NoError(t, err)
	assert.Contains(t, string(listRaw), `"learning_paths":[]`)
}

//nolint:exhaustruct //fixture sets only the fields under test
func TestProgressFrom_MapsCounts(t *testing.T) {
	id, mid := uuid.New(), uuid.New()
	out := progressFrom(&domain.Progress{
		PathID: id, Title: "T", TotalItems: 3, CompletedItems: 1,
		Modules: []domain.ModuleProgress{
			{ID: mid, Title: "M", TotalItems: 3, CompletedItems: 1},
		},
	})
	assert.Equal(t, id.String(), out.LearningPathID)
	assert.Equal(t, int32(3), out.TotalItems)
	require.Len(t, out.Modules, 1)
	assert.Equal(t, mid.String(), out.Modules[0].ID)
	assert.Equal(t, int32(1), out.Modules[0].CompletedItems)
}

//nolint:exhaustruct //fixture sets only the fields under test
func TestResultDTOs_UseSnakeCaseJSON(t *testing.T) {
	raw, err := json.Marshal(GetLearningPathResponse{
		LearningPath: LearningPath{
			ID:        "p",
			UserID:    "u",
			CreatedAt: "c",
			UpdatedAt: "u",
			Modules: []Module{{
				LearningPathID: "p",
				Quiz:           []QuizQuestion{{Options: []string{}}},
			}},
			Resources:          []Resource{},
			ReminderSchedules:  map[string]string{},
			ModuleCount:        1,
			ItemCount:          2,
			CompletedItemCount: 3,
		},
	})
	require.NoError(t, err)
	for _, key := range []string{
		`"learning_path"`, `"user_id"`, `"created_at"`, `"learning_path_id"`,
		`"correct_answer_index"`,
	} {
		assert.Contains(t, string(raw), key)
	}
	quizRaw, err := json.Marshal(QuizQuestion{Options: []string{}})
	require.NoError(t, err)
	assert.Equal(t, `{"prompt":"","options":[],"correct_answer_index":0}`, string(quizRaw))
}
