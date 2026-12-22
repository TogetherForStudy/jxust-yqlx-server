package constant

import "testing"

func TestIsPublicConfigKey(t *testing.T) {
	public := []string{
		ConfigKeyExchangeNotice, ConfigKeyTestList, ConfigKeyQualificationList, ConfigKeyCompetitionList,
		ConfigKeyMajorQA, ConfigKeyMajorData, ConfigKeyMajorList, ConfigKeyMajorExplain, ConfigKeyMajorNotice,
		ConfigKeySemesters, ConfigKeyByGPA, ConfigKeyGroupChat,
	}
	for _, key := range public {
		if !IsPublicConfigKey(key) {
			t.Fatalf("expected %s to be public", key)
		}
	}
	for _, key := range []string{"jwt_secret", "internal.only", "", "semesters "} {
		if IsPublicConfigKey(key) {
			t.Fatalf("expected %q to be private", key)
		}
	}
	if len(PublicConfigKeys()) != len(public) {
		t.Fatalf("PublicConfigKeys size mismatch: %v", PublicConfigKeys())
	}
}
