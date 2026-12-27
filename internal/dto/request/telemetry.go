package request

// TelemetryEventInput 由服务层逐条校验事件白名单，单条无效事件只计入 dropped。
type TelemetryEventInput struct {
	Event string         `json:"event"`
	Props map[string]any `json:"props"`
}

// IngestTelemetryRequest 批量遥测上报请求
type IngestTelemetryRequest struct {
	Events []TelemetryEventInput `json:"events" binding:"required,min=1,max=25"`
}
