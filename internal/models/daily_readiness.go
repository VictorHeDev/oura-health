package models

type DailyReadinessContributors struct {
	ActivityBalance     *int `json:"activity_balance"`
	BodyTemperature     *int `json:"body_temperature"`
	HRVBalance          *int `json:"hrv_balance"`
	PreviousDayActivity *int `json:"previous_day_activity"`
	PreviousNight       *int `json:"previous_night"`
	RecoveryIndex       *int `json:"recovery_index"`
	RestingHeartRate    *int `json:"resting_heart_rate"`
	SleepBalance        *int `json:"sleep_balance"`
}

type DailyReadiness struct {
	ID                        string                     `json:"id"`
	Day                       string                     `json:"day"`
	Score                     *int                       `json:"score"`
	TemperatureDeviation      *float64                   `json:"temperature_deviation"`
	TemperatureTrendDeviation *float64                   `json:"temperature_trend_deviation"`
	Timestamp                 string                     `json:"timestamp"`
	Contributors              DailyReadinessContributors `json:"contributors"`
}
