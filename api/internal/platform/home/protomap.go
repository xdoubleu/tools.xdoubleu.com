package home

import (
	homev1 "tools.xdoubleu.com/gen/home/v1"
)

// Proto maps the home summary to its wire message.
func Proto(t *Today) *homev1.GetTodayResponse {
	return &homev1.GetTodayResponse{
		Reading:  reading(t.Reading),
		Feeds:    feeds(t.Feeds),
		Meals:    meals(t.Meals),
		Shopping: shopping(t.Shopping),
		Watching: watching(t.Watching),
		Learning: learning(t.Learning),
		Factory:  attention(t.Attention),
	}
}

//nolint:gosec // counts are bounded by the list sizes
func reading(l *List[ReadingBook]) *homev1.TodayReading {
	if l == nil {
		return nil
	}
	block := &homev1.TodayReading{}
	for _, b := range l.Items {
		block.Books = append(block.Books, &homev1.TodayBook{
			Id:              b.ID,
			Title:           b.Title,
			Authors:         b.Authors,
			ProgressPercent: int32(b.ProgressPercent),
		})
	}
	return block
}

//nolint:gosec // counts are bounded by the list sizes
func feeds(f *TodayFeeds) *homev1.TodayFeeds {
	if f == nil {
		return nil
	}
	block := &homev1.TodayFeeds{UnreadCount: int32(f.UnreadCount)}
	for _, it := range f.Items {
		block.Items = append(block.Items, &homev1.TodayFeedItem{
			Id:        it.ID,
			Title:     it.Title,
			FeedTitle: it.FeedTitle,
			Url:       it.URL,
		})
	}
	return block
}

func meals(l *List[Meal]) *homev1.TodayMeals {
	if l == nil {
		return nil
	}
	block := &homev1.TodayMeals{}
	for _, m := range l.Items {
		block.Meals = append(block.Meals, &homev1.TodayMeal{
			Date: m.Date, Slot: m.Slot, Name: m.Name,
		})
	}
	return block
}

//nolint:gosec // counts are bounded by the list sizes
func shopping(n *int) *homev1.TodayShopping {
	if n == nil {
		return nil
	}
	return &homev1.TodayShopping{ItemCount: int32(*n)}
}

func watching(l *List[WatchingTitle]) *homev1.TodayWatching {
	if l == nil {
		return nil
	}
	block := &homev1.TodayWatching{}
	for _, w := range l.Items {
		block.Titles = append(block.Titles, &homev1.TodayTitle{
			Id: w.ID, Title: w.Title, HasNewSeason: w.HasNewSeason,
		})
	}
	return block
}

func learning(l *List[LearningPath]) *homev1.TodayLearning {
	if l == nil {
		return nil
	}
	block := &homev1.TodayLearning{}
	for _, p := range l.Items {
		block.Paths = append(block.Paths, &homev1.TodayPath{
			Id: p.ID, Title: p.Title,
		})
	}
	return block
}

func attention(l *List[AttentionTask]) *homev1.TodayFactory {
	if l == nil {
		return nil
	}
	block := &homev1.TodayFactory{}
	for _, task := range l.Items {
		block.Tasks = append(block.Tasks, &homev1.TodayTask{
			Ref: task.Ref, Title: task.Title, Status: task.Status,
		})
	}
	return block
}
