package models

type DailySleepContributors struct {
	DeepSleep   *int `json:"deep_sleep"`
	Efficiency  *int `json:"efficiency"`
	Latency     *int `json:"latency"`
	RemSleep    *int `json:"rem_sleep"`
	Restfulness *int `json:"restfulness"`
	Timing      *int `json:"timing"`
	TotalSleep  *int `json:"total_sleep"`
}

type DailySleep struct {
	ID           string                 `json:"id"`
	Day          string                 `json:"day"`
	Score        *int                   `json:"score"`
	Timestamp    string                 `json:"timestamp"`
	Contributors DailySleepContributors `json:"contributors"`
}
