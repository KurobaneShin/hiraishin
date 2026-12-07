package sensor

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/KurobaneShin/hiraishin/internal/config"
)

type AccountReader struct {
	home   string
	emails map[string]string
}

func NewAccountReader(home string) *AccountReader {
	return &AccountReader{home: home, emails: map[string]string{}}
}

func (r *AccountReader) Read(cfg *config.Config) map[string]config.Account {
	out := map[string]config.Account{}
	for id, p := range cfg.Providers {
		if p.Harness != config.HarnessClaudeCode {
			continue
		}
		dir := ClaudeDir(p, r.home)
		a, ok := claudeAccount(dir)
		if !ok {
			continue
		}
		key := dir + "\x00" + a.OrgID + "\x00" + a.AccountID
		email, seen := r.emails[key]
		if !seen {
			email = r.claudeEmail(p, dir, a.AccountID)
			r.emails[key] = email
		}
		a.Email = email
		out[id] = a
	}
	return out
}

func claudeAccount(dir string) (config.Account, bool) {
	b, err := os.ReadFile(filepath.Join(dir, ".credentials.json"))
	if err != nil {
		return config.Account{}, false
	}
	var doc struct {
		OAuth struct {
			SubscriptionType string `json:"subscriptionType"`
			RateLimitTier    string `json:"rateLimitTier"`
			OrganizationUUID string `json:"organizationUuid"`
			AccountUUID      string `json:"accountUuid"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(b, &doc) != nil || (doc.OAuth.OrganizationUUID == "" && doc.OAuth.AccountUUID == "") {
		return config.Account{}, false
	}
	o := doc.OAuth
	return config.Account{Plan: o.SubscriptionType, Tier: o.RateLimitTier, OrgID: o.OrganizationUUID, AccountID: o.AccountUUID}, true
}

func (r *AccountReader) claudeEmail(p config.Provider, dir, accountID string) string {
	paths := []string{filepath.Join(dir, ".claude.json")}
	if p.ConfigDir == "" || filepath.Clean(dir) == filepath.Join(r.home, ".claude") {
		paths = append(paths, filepath.Join(r.home, ".claude.json"))
	}
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var doc struct {
			OAuthAccount struct {
				AccountUUID  string `json:"accountUuid"`
				EmailAddress string `json:"emailAddress"`
			} `json:"oauthAccount"`
		}
		if json.Unmarshal(b, &doc) == nil && doc.OAuthAccount.AccountUUID == accountID && doc.OAuthAccount.EmailAddress != "" {
			return doc.OAuthAccount.EmailAddress
		}
	}
	return ""
}
