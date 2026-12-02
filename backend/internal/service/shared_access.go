package service

import (
	"context"
	"net/http"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/xai"
)

var (
	ErrInvalidSharedResources = infraerrors.BadRequest("INVALID_SHARED_RESOURCES", "An API key or group is no longer available")
	ErrSharedResourceNotFound = infraerrors.NotFound("SHARED_RESOURCE_NOT_FOUND", "Shared resource not found")
	ErrSharedResetUnsupported = infraerrors.BadRequest("SHARED_RESET_UNSUPPORTED", "This limit cannot be reset")
)

type SharedKey struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Status     string `json:"status"`
	OwnerEmail string `json:"owner_email,omitempty"`
}

type SharedKeySpending struct {
	SharedKey
	TodayCost     float64 `json:"today_cost"`
	Last30DayCost float64 `json:"last_30_day_cost"`
}

type SharedGroup struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
}

type SharedAccount struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
}

type SharedQuotaWindow struct {
	Name     string     `json:"name"`
	Unit     string     `json:"unit"`
	Used     float64    `json:"used"`
	Limit    float64    `json:"limit"`
	ResetsAt *time.Time `json:"resets_at,omitempty"`
}

type SharedAccountLimits struct {
	Windows        []SharedQuotaWindow `json:"windows"`
	LocalReset     bool                `json:"local_reset"`
	ResetCredits   int                 `json:"reset_credits"`
	UsageAvailable bool                `json:"usage_available"`
}

type SharedResetResult struct {
	Outcome string `json:"outcome"`
	Warning bool   `json:"warning,omitempty"`
}

type SharedAccessRepository interface {
	Replace(ctx context.Context, userID int64, keyIDs, groupIDs []int64) error
	ListKeys(ctx context.Context, userID int64, includeOwner bool) ([]SharedKey, error)
	ListKeyChoices(ctx context.Context, search string, params pagination.PaginationParams) ([]SharedKey, int64, error)
	RevealKey(ctx context.Context, userID, keyID int64) (string, error)
	ListGroups(ctx context.Context, userID int64) ([]SharedGroup, error)
	CheckGroup(ctx context.Context, userID, groupID int64) error
	CheckAccount(ctx context.Context, userID, groupID, accountID int64) error
}

type SharedAccessService struct {
	shares       SharedAccessRepository
	accounts     AccountRepository
	usage        *UsageService
	accountUsage *AccountUsageService
	admin        AdminService
	openAI       *OpenAIQuotaService
	claude       *ClaudeResetCreditService
	rateLimits   *RateLimitService
}

func NewSharedAccessService(shares SharedAccessRepository, accounts AccountRepository, usage *UsageService,
	accountUsage *AccountUsageService, admin AdminService, openAI *OpenAIQuotaService,
	claude *ClaudeResetCreditService, rateLimits *RateLimitService) *SharedAccessService {
	return &SharedAccessService{shares, accounts, usage, accountUsage, admin, openAI, claude, rateLimits}
}

func (s *SharedAccessService) GetGrants(ctx context.Context, userID int64) ([]SharedKey, []SharedGroup, error) {
	if _, err := s.admin.GetUser(ctx, userID); err != nil {
		return nil, nil, err
	}
	keys, err := s.shares.ListKeys(ctx, userID, true)
	if err != nil {
		return nil, nil, err
	}
	groups, err := s.shares.ListGroups(ctx, userID)
	return keys, groups, err
}

func (s *SharedAccessService) ReplaceGrants(ctx context.Context, userID int64, keyIDs, groupIDs []int64) error {
	return s.shares.Replace(ctx, userID, keyIDs, groupIDs)
}

func (s *SharedAccessService) ListKeyChoices(ctx context.Context, search string, params pagination.PaginationParams) ([]SharedKey, int64, error) {
	return s.shares.ListKeyChoices(ctx, search, params)
}

func (s *SharedAccessService) GetSharedAccess(ctx context.Context, userID int64) ([]SharedKeySpending, []SharedGroup, error) {
	keys, err := s.shares.ListKeys(ctx, userID, false)
	if err != nil {
		return nil, nil, err
	}
	groups, err := s.shares.ListGroups(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	spending := make([]SharedKeySpending, 0, len(keys))
	if len(keys) == 0 {
		return spending, groups, nil
	}

	ids := make([]int64, 0, len(keys))
	for _, key := range keys {
		ids = append(ids, key.ID)
	}
	stats, err := s.usage.GetBatchAPIKeyUsageStats(ctx, ids, time.Time{}, time.Time{})
	if err != nil {
		return nil, nil, err
	}
	for _, key := range keys {
		entry := SharedKeySpending{SharedKey: key}
		if stat := stats[key.ID]; stat != nil {
			entry.TodayCost = stat.TodayActualCost
			entry.Last30DayCost = stat.TotalActualCost
		}
		spending = append(spending, entry)
	}
	return spending, groups, nil
}

func (s *SharedAccessService) RevealKey(ctx context.Context, userID, keyID int64) (string, error) {
	return s.shares.RevealKey(ctx, userID, keyID)
}

func (s *SharedAccessService) ListAccounts(ctx context.Context, userID, groupID int64, params pagination.PaginationParams) ([]SharedAccount, int64, error) {
	if err := s.shares.CheckGroup(ctx, userID, groupID); err != nil {
		return nil, 0, err
	}
	accounts, page, err := s.accounts.ListWithFilters(ctx, params, "", "", "", "", groupID, "")
	if err != nil {
		return nil, 0, err
	}
	items := make([]SharedAccount, 0, len(accounts))
	for _, account := range accounts {
		items = append(items, SharedAccount{ID: account.ID, Name: account.Name, Platform: account.Platform})
	}
	return items, page.Total, nil
}

func (s *SharedAccessService) getAccount(ctx context.Context, userID, groupID, accountID int64) (*Account, error) {
	if err := s.shares.CheckAccount(ctx, userID, groupID, accountID); err != nil {
		return nil, err
	}
	return s.accounts.GetByID(ctx, accountID)
}

func (s *SharedAccessService) GetLimits(ctx context.Context, userID, groupID, accountID int64) (*SharedAccountLimits, error) {
	account, err := s.getAccount(ctx, userID, groupID, accountID)
	if err != nil {
		return nil, err
	}
	view := &SharedAccountLimits{Windows: make([]SharedQuotaWindow, 0)}
	view.LocalReset = accountSupportsSharedLocalReset(account)
	if view.LocalReset {
		daily, weekly := account.GetQuotaDailyUsed(), account.GetQuotaWeeklyUsed()
		if account.IsDailyQuotaPeriodExpired() {
			daily = 0
		}
		if account.IsWeeklyQuotaPeriodExpired() {
			weekly = 0
		}
		for _, window := range []SharedQuotaWindow{
			{Name: "total", Unit: "usd", Used: account.GetQuotaUsed(), Limit: account.GetQuotaLimit()},
			{Name: "day", Unit: "usd", Used: daily, Limit: account.GetQuotaDailyLimit()},
			{Name: "week", Unit: "usd", Used: weekly, Limit: account.GetQuotaWeeklyLimit()},
		} {
			if window.Limit > 0 {
				view.Windows = append(view.Windows, window)
			}
		}
	}

	// An upstream lookup for a shadow can use credentials and quotas from its parent.
	if account.IsCredentialShadow() {
		return view, nil
	}
	usage, err := s.accountUsage.GetUsageForAccount(ctx, account)
	if err == nil && usage != nil {
		view.UsageAvailable = usage.Error == ""
		view.Windows = appendSharedUsageWindows(view.Windows, usage)
	}
	if account.Type != AccountTypeOAuth || account.IsSyntheticUITest() {
		return view, nil
	}
	switch account.Platform {
	case PlatformOpenAI:
		if quota, err := s.openAI.QueryUsage(ctx, accountID); err == nil && quota != nil && quota.RateLimitResetCredits != nil {
			view.ResetCredits = quota.RateLimitResetCredits.AvailableCount
		}
	case PlatformAnthropic:
		if credits, err := s.claude.Query(ctx, accountID); err == nil && credits != nil {
			for _, credit := range credits.Credits {
				if credit.Redeemable {
					view.ResetCredits += credit.ResetsLeft
				}
			}
		}
	}
	return view, nil
}

func appendSharedUsageWindows(windows []SharedQuotaWindow, usage *UsageInfo) []SharedQuotaWindow {
	for _, entry := range []struct {
		name     string
		progress *UsageProgress
	}{
		{"five_hour", usage.FiveHour},
		{"seven_day", usage.SevenDay},
		{"seven_day_sonnet", usage.SevenDaySonnet},
		{"seven_day_fable", usage.SevenDayFable},
		{"thirty_day", usage.ThirtyDay},
		{"gemini_shared_daily", usage.GeminiSharedDaily},
		{"gemini_pro_daily", usage.GeminiProDaily},
		{"gemini_flash_daily", usage.GeminiFlashDaily},
		{"gemini_shared_minute", usage.GeminiSharedMinute},
		{"gemini_pro_minute", usage.GeminiProMinute},
		{"gemini_flash_minute", usage.GeminiFlashMinute},
	} {
		if p := entry.progress; p != nil {
			window := SharedQuotaWindow{Name: entry.name, Unit: "percent", Used: p.Utilization, Limit: 100, ResetsAt: p.ResetsAt}
			if p.LimitRequests > 0 {
				window.Unit, window.Used, window.Limit = "requests", float64(p.UsedRequests), float64(p.LimitRequests)
			}
			windows = append(windows, window)
		}
	}
	for name, quota := range usage.AntigravityQuota {
		if quota != nil {
			resetAt, _ := time.Parse(time.RFC3339, quota.ResetTime)
			windows = append(windows, SharedQuotaWindow{Name: name, Unit: "percent", Used: float64(quota.Utilization), Limit: 100, ResetsAt: sharedResetTime(resetAt)})
		}
	}
	for _, entry := range []struct {
		name  string
		unit  string
		quota *xai.QuotaWindow
	}{
		{"grok_requests", "requests", usage.GrokRequestQuota},
		{"grok_tokens", "tokens", usage.GrokTokenQuota},
	} {
		if q := entry.quota; q != nil && q.Limit != nil && q.Remaining != nil {
			resetAt, _ := time.Parse(time.RFC3339, q.ResetAt)
			windows = append(windows, SharedQuotaWindow{Name: entry.name, Unit: entry.unit, Used: float64(*q.Limit - *q.Remaining), Limit: float64(*q.Limit), ResetsAt: sharedResetTime(resetAt)})
		}
	}
	return windows
}

func sharedResetTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func accountSupportsSharedLocalReset(account *Account) bool {
	return !account.IsCredentialShadow() && account.SupportsAccountQuota() && account.HasAnyQuotaLimit()
}

func (s *SharedAccessService) Reset(ctx context.Context, userID, groupID, accountID int64, kind, idempotencyKey string) (SharedResetResult, error) {
	account, err := s.getAccount(ctx, userID, groupID, accountID)
	if err != nil {
		return SharedResetResult{}, err
	}

	if kind == "local" && accountSupportsSharedLocalReset(account) {
		err := s.admin.ResetAccountQuota(ctx, accountID)
		return SharedResetResult{Outcome: "reset"}, err
	}
	if kind != "upstream" || account.Type != AccountTypeOAuth || account.IsCredentialShadow() || account.IsSyntheticUITest() {
		return SharedResetResult{}, ErrSharedResetUnsupported
	}
	switch account.Platform {
	case PlatformOpenAI:
		result, err := s.openAI.ResetCredit(ctx, accountID)
		if err != nil || result == nil {
			// The provider response can carry account metadata, and a failed request
			// can have reached the provider. Return a safe, replayable outcome.
			return SharedResetResult{Outcome: "unknown"}, nil
		}
		postCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 8*time.Second)
		defer cancel()
		post := RunOpenAIQuotaResetPostProcess(postCtx, accountID, s.openAI, s.rateLimits, s.accounts.GetByID)
		return SharedResetResult{Outcome: "reset", Warning: post.WarningCode != ""}, nil
	case PlatformAnthropic:
		result, err := s.claude.Redeem(ctx, accountID, idempotencyKey)
		if err != nil {
			return SharedResetResult{}, infraerrors.New(http.StatusBadGateway, "SHARED_RESET_FAILED", "Could not confirm the provider reset")
		}
		if result != nil {
			return SharedResetResult{Outcome: result.Outcome}, nil
		}
		return SharedResetResult{Outcome: "unknown"}, nil
	default:
		return SharedResetResult{}, ErrSharedResetUnsupported
	}
}
