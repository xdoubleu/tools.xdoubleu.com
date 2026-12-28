package domain

// QuizPassPercent is the share of right answers that passes a module's quiz.
const QuizPassPercent = 100

const (
	percent        = 100
	checkpointType = "checkpoint"
)

// QuizCheckpoint is the item that passing the module's quiz completes: its last
// checkpoint, else its last item. False without a quiz or without items.
func (m Module) QuizCheckpoint() (Item, bool) {
	if len(m.Quiz) == 0 || len(m.Items) == 0 {
		//nolint:exhaustruct // no item
		return Item{}, false
	}
	for i := len(m.Items) - 1; i >= 0; i-- {
		if m.Items[i].Type == checkpointType {
			return m.Items[i], true
		}
	}
	return m.Items[len(m.Items)-1], true
}

// QuizPassed reports whether the quiz's checkpoint is complete.
func (m Module) QuizPassed() bool {
	item, ok := m.QuizCheckpoint()
	return ok && item.Completed
}

// QuizResult is how one attempt at a quiz went.
type QuizResult struct {
	Correct []bool
	Percent int
	Passed  bool
}

// Grade marks the chosen option of each question; one without an answer is
// wrong.
func (m Module) Grade(answers []int) QuizResult {
	result := QuizResult{Correct: make([]bool, len(m.Quiz)), Percent: 0, Passed: false}
	if len(m.Quiz) == 0 {
		return result
	}
	right := 0
	for i, q := range m.Quiz {
		if i < len(answers) && answers[i] == q.CorrectAnswerIndex {
			result.Correct[i] = true
			right++
		}
	}
	// Rounded to the nearest whole percent.
	result.Percent = (right*percent + len(m.Quiz)/2) / len(m.Quiz)
	result.Passed = result.Percent >= QuizPassPercent
	return result
}
