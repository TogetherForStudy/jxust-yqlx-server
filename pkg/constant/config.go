package constant

const DefaultDBMaxOpenConns = 24

const (
	RuntimeDebug   = "debug"
	RuntimeTest    = "test"
	RuntimeRelease = "release"
)

// 对 MCP / 小程序公开的系统配置键。管理端仍可读写全部 key。
const (
	ConfigKeyExchangeNotice    = "exchangeNotice"
	ConfigKeyTestList          = "testlist"
	ConfigKeyQualificationList = "qualificationList"
	ConfigKeyCompetitionList   = "competitionList"
	ConfigKeyMajorQA           = "majorQA"
	ConfigKeyMajorData         = "majorData"
	ConfigKeyMajorList         = "majorList"
	ConfigKeyMajorExplain      = "majorExplain"
	ConfigKeyMajorNotice       = "majorNotice"
	ConfigKeyByGPA             = "bygpa"
	ConfigKeyGroupChat         = "GROUPCHAT"
)

var publicConfigKeys = map[string]struct{}{
	ConfigKeyExchangeNotice:    {},
	ConfigKeyTestList:          {},
	ConfigKeyQualificationList: {},
	ConfigKeyCompetitionList:   {},
	ConfigKeyMajorQA:           {},
	ConfigKeyMajorData:         {},
	ConfigKeyMajorList:         {},
	ConfigKeyMajorExplain:      {},
	ConfigKeyMajorNotice:       {},
	ConfigKeySemesters:         {},
	ConfigKeyByGPA:             {},
	ConfigKeyGroupChat:         {},
}

func IsPublicConfigKey(key string) bool {
	_, ok := publicConfigKeys[key]
	return ok
}

func PublicConfigKeys() []string {
	keys := make([]string, 0, len(publicConfigKeys))
	for key := range publicConfigKeys {
		keys = append(keys, key)
	}
	return keys
}
