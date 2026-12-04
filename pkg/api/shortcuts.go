package api

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mayswind/ezbookkeeping/pkg/core"
	"github.com/mayswind/ezbookkeeping/pkg/duplicatechecker"
	"github.com/mayswind/ezbookkeeping/pkg/errs"
	"github.com/mayswind/ezbookkeeping/pkg/log"
	"github.com/mayswind/ezbookkeeping/pkg/models"
	"github.com/mayswind/ezbookkeeping/pkg/services"
	"github.com/mayswind/ezbookkeeping/pkg/settings"
	"github.com/mayswind/ezbookkeeping/pkg/utils"
	"github.com/mayswind/ezbookkeeping/pkg/uuid"
)

const shortcutPathSeparator = " / "

var (
	errShortcutAmountMissing      = errs.NewShortcutError(1, "Brak kwoty (amount)")
	errShortcutAmountInvalid      = errs.NewShortcutError(2, "Nieprawidłowa kwota – użyj np. 12,50 lub 1234")
	errShortcutAmountNotPositive  = errs.NewShortcutError(3, "Kwota musi być większa od zera")
	errShortcutAmountTooPrecise   = errs.NewShortcutError(4, "Kwota może mieć maksymalnie 2 miejsca po przecinku")
	errShortcutAmountTooLarge     = errs.NewShortcutError(5, "Kwota jest zbyt duża")
	errShortcutTitleInvalid       = errs.NewShortcutError(6, "Tytuł (title) jest wymagany i może mieć maksymalnie 255 znaków")
	errShortcutNoExpenseCategory  = errs.NewShortcutError(7, "Brak widocznych kategorii wydatków – dodaj kategorię w aplikacji")
	errShortcutCategoryNotFound   = errs.NewShortcutError(8, "Nie znaleziono kategorii wydatku o podanej nazwie")
	errShortcutCategoryAmbiguous  = errs.NewShortcutError(9, "Nazwa kategorii jest niejednoznaczna – podaj ją w formie \"Nadrzędna / Podkategoria\"")
	errShortcutNoAccount          = errs.NewShortcutError(10, "Brak dostępnych kont – dodaj konto w aplikacji")
	errShortcutAccountNotFound    = errs.NewShortcutError(11, "Nie znaleziono konta o podanej nazwie")
	errShortcutAccountAmbiguous   = errs.NewShortcutError(12, "Nazwa konta jest niejednoznaczna – użyj formy \"Nazwa (WALUTA)\"")
	errShortcutAmountFieldInvalid = errs.NewShortcutError(13, "Pole amount musi być tekstem lub liczbą")
)

// ShortcutsApi represents the shortcut-friendly api (for iOS Shortcuts and similar tools)
type ShortcutsApi struct {
	ApiUsingConfig
	ApiUsingDuplicateChecker
	transactions          *services.TransactionService
	transactionCategories *services.TransactionCategoryService
	accounts              *services.AccountService
	users                 *services.UserService
}

// Initialize a shortcuts api singleton instance
var (
	Shortcuts = &ShortcutsApi{
		ApiUsingConfig: ApiUsingConfig{
			container: settings.Container,
		},
		ApiUsingDuplicateChecker: ApiUsingDuplicateChecker{
			ApiUsingConfig: ApiUsingConfig{
				container: settings.Container,
			},
			duplicateChecker: duplicatechecker.Container,
		},
		transactions:          services.Transactions,
		transactionCategories: services.TransactionCategories,
		accounts:              services.Accounts,
		users:                 services.Users,
	}
)

// shortcutCategory is a selectable expense sub-category
type shortcutCategory struct {
	Id         int64
	Name       string // sub-category name
	ParentName string // parent category name
	FullName   string // "<Parent> / <Sub>"
}

// shortcutAccount is a selectable account
type shortcutAccount struct {
	Id       int64
	Name     string
	Currency string
	FullName string // "<Name> (<CUR>)"
}

// ExpenseCategoriesHandler returns the selectable expense sub-categories as a list of strings
func (a *ShortcutsApi) ExpenseCategoriesHandler(c *core.WebContext) (any, *errs.Error) {
	uid := c.GetCurrentUid()
	categories, err := a.getShortcutCategories(c, uid)

	if err != nil {
		return nil, err
	}

	result := make([]string, len(categories))

	for i, category := range categories {
		result[i] = category.FullName
	}

	return result, nil
}

// ExpenseCategoryTreeHandler returns the selectable expense categories as two levels: parent names (in app order) and sub-category names for each parent
func (a *ShortcutsApi) ExpenseCategoryTreeHandler(c *core.WebContext) (any, *errs.Error) {
	uid := c.GetCurrentUid()
	categories, err := a.getShortcutCategories(c, uid)

	if err != nil {
		return nil, err
	}

	return buildShortcutCategoryTree(categories), nil
}

// AccountsHandler returns the selectable accounts as a list of strings
func (a *ShortcutsApi) AccountsHandler(c *core.WebContext) (any, *errs.Error) {
	uid := c.GetCurrentUid()
	accounts, err := a.getShortcutAccounts(c, uid)

	if err != nil {
		return nil, err
	}

	result := make([]string, len(accounts))

	for i, account := range accounts {
		result[i] = account.FullName
	}

	return result, nil
}

// ExpenseCreateHandler creates a new expense transaction from a simple request
func (a *ShortcutsApi) ExpenseCreateHandler(c *core.WebContext) (any, *errs.Error) {
	var req models.ShortcutExpenseCreateRequest
	err := c.ShouldBindJSON(&req)

	if err != nil {
		log.Warnf(c, "[shortcuts.ExpenseCreateHandler] parse request failed, because %s", err.Error())
		return nil, errs.NewShortcutError(14, "Nieprawidłowe dane żądania – oczekiwany JSON z polami amount, title, category")
	}

	amount, parseErr := parseShortcutAmountValue(req.Amount)

	if parseErr != nil {
		return nil, parseErr
	}

	title := strings.TrimSpace(req.Title)
	titleLength := utf8.RuneCountInString(title)

	if titleLength < 1 || titleLength > 255 {
		return nil, errShortcutTitleInvalid
	}

	uid := c.GetCurrentUid()
	user, err := a.users.GetUserById(c, uid)

	if err != nil {
		if !errs.IsCustomError(err) {
			log.Errorf(c, "[shortcuts.ExpenseCreateHandler] failed to get user, because %s", err.Error())
		}

		return nil, errs.ErrUserNotFound
	}

	categories, categoriesErr := a.getShortcutCategories(c, uid)

	if categoriesErr != nil {
		return nil, categoriesErr
	}

	category, resolveErr := resolveShortcutCategory(categories, shortcutCategoryInput(req.Category, req.Subcategory))

	if resolveErr != nil {
		return nil, resolveErr
	}

	accounts, accountsErr := a.getShortcutAccounts(c, uid)

	if accountsErr != nil {
		return nil, accountsErr
	}

	account, resolveErr := resolveShortcutAccount(accounts, req.Account, user.DefaultAccountId)

	if resolveErr != nil {
		return nil, resolveErr
	}

	clientTimezone := getShortcutTimezone(c)
	now := time.Now()
	_, offsetSeconds := now.In(clientTimezone).Zone()

	transaction := &models.Transaction{
		Uid:               uid,
		Type:              models.TRANSACTION_DB_TYPE_EXPENSE,
		CategoryId:        category.Id,
		TransactionTime:   utils.GetMinTransactionTimeFromUnixTime(now.Unix()),
		TimezoneUtcOffset: int16(offsetSeconds / 60),
		AccountId:         account.Id,
		Amount:            amount,
		Comment:           title,
		CreatedIp:         c.ClientIP(),
	}

	usedAccounts, getErr := a.accounts.GetAccountsByAccountIds(c, uid, []int64{account.Id})

	if getErr != nil || usedAccounts[account.Id] == nil {
		log.Errorf(c, "[shortcuts.ExpenseCreateHandler] failed to get account for user \"uid:%d\"", uid)
		return nil, errs.ErrSourceAccountNotFound
	}

	if !user.CanEditTransactionByTransactionTime(transaction.TransactionTime, clientTimezone, usedAccounts[account.Id], nil) {
		return nil, errs.ErrCannotCreateTransactionWithThisTransactionTime
	}

	clientSessionId := utils.Int64ToString(a.transactions.GenerateUuid(uuid.UUID_TYPE_TRANSACTION))

	if a.CurrentConfig().EnableDuplicateSubmissionsCheck {
		if found, _ := a.GetSubmissionRemark(duplicatechecker.DUPLICATE_CHECKER_TYPE_NEW_TRANSACTION, uid, clientSessionId); found {
			return nil, errs.ErrOperationFailed
		}
	}

	err = a.transactions.CreateTransaction(c, transaction, nil, nil)

	if err != nil {
		log.Errorf(c, "[shortcuts.ExpenseCreateHandler] failed to create transaction for user \"uid:%d\", because %s", uid, err.Error())
		return nil, errs.Or(err, errs.ErrOperationFailed)
	}

	log.Infof(c, "[shortcuts.ExpenseCreateHandler] user \"uid:%d\" has created a new transaction \"id:%d\" successfully", uid, transaction.TransactionId)

	a.SetSubmissionRemarkIfEnable(duplicatechecker.DUPLICATE_CHECKER_TYPE_NEW_TRANSACTION, uid, clientSessionId, utils.Int64ToString(transaction.TransactionId))

	return &models.ShortcutExpenseCreateResponse{
		Id:      utils.Int64ToString(transaction.TransactionId),
		Message: formatShortcutExpenseMessage(amount, account.Currency, title, category.FullName, account.Name),
	}, nil
}

func (a *ShortcutsApi) getShortcutCategories(c *core.WebContext, uid int64) ([]*shortcutCategory, *errs.Error) {
	all, err := a.transactionCategories.GetAllCategoriesByUid(c, uid, models.CATEGORY_TYPE_EXPENSE, -1)

	if err != nil {
		log.Errorf(c, "[shortcuts.getShortcutCategories] failed to get categories for user \"uid:%d\", because %s", uid, err.Error())
		return nil, errs.Or(err, errs.ErrOperationFailed)
	}

	return buildShortcutCategories(all), nil
}

func (a *ShortcutsApi) getShortcutAccounts(c *core.WebContext, uid int64) ([]*shortcutAccount, *errs.Error) {
	all, err := a.accounts.GetAllAccountsByUid(c, uid)

	if err != nil {
		log.Errorf(c, "[shortcuts.getShortcutAccounts] failed to get accounts for user \"uid:%d\", because %s", uid, err.Error())
		return nil, errs.Or(err, errs.ErrOperationFailed)
	}

	return buildShortcutAccounts(all), nil
}

// getShortcutTimezone returns the client timezone when the timezone headers are present and valid, otherwise the server local timezone
func getShortcutTimezone(c *core.WebContext) *time.Location {
	if c.GetHeader(core.ClientTimezoneNameHeaderName) != "" || c.GetHeader(core.ClientTimezoneOffsetHeaderName) != "" {
		location, err := c.GetClientTimezone()

		if err == nil && location != nil {
			return location
		}
	}

	return time.Local
}

// buildShortcutCategories returns visible expense sub-categories in the app display order
func buildShortcutCategories(all []*models.TransactionCategory) []*shortcutCategory {
	parents := make([]*models.TransactionCategory, 0)
	children := make(map[int64][]*models.TransactionCategory)

	for _, category := range all {
		if category.Deleted || category.Hidden || category.Type != models.CATEGORY_TYPE_EXPENSE {
			continue
		}

		if category.ParentCategoryId == 0 {
			parents = append(parents, category)
		} else {
			children[category.ParentCategoryId] = append(children[category.ParentCategoryId], category)
		}
	}

	sort.SliceStable(parents, func(i, j int) bool {
		if parents[i].DisplayOrder != parents[j].DisplayOrder {
			return parents[i].DisplayOrder < parents[j].DisplayOrder
		}

		return parents[i].CategoryId < parents[j].CategoryId
	})

	result := make([]*shortcutCategory, 0)

	for _, parent := range parents {
		subs := children[parent.CategoryId]

		sort.SliceStable(subs, func(i, j int) bool {
			if subs[i].DisplayOrder != subs[j].DisplayOrder {
				return subs[i].DisplayOrder < subs[j].DisplayOrder
			}

			return subs[i].CategoryId < subs[j].CategoryId
		})

		for _, sub := range subs {
			result = append(result, &shortcutCategory{
				Id:         sub.CategoryId,
				Name:       sub.Name,
				ParentName: parent.Name,
				FullName:   parent.Name + shortcutPathSeparator + sub.Name,
			})
		}
	}

	return result
}

// buildShortcutCategoryTree groups the selectable sub-categories by parent name, keeping the app display order; parents without visible sub-categories are skipped
func buildShortcutCategoryTree(categories []*shortcutCategory) *models.ShortcutExpenseCategoryTreeResponse {
	result := &models.ShortcutExpenseCategoryTreeResponse{
		Categories:    make([]string, 0),
		Subcategories: make(map[string][]string),
	}

	for _, category := range categories {
		if _, exists := result.Subcategories[category.ParentName]; !exists {
			result.Categories = append(result.Categories, category.ParentName)
		}

		result.Subcategories[category.ParentName] = append(result.Subcategories[category.ParentName], category.Name)
	}

	return result
}

// shortcutCategoryInput combines the category and the optional sub-category field into one lookup name
func shortcutCategoryInput(category string, subcategory string) string {
	if strings.TrimSpace(subcategory) == "" {
		return category
	}

	if strings.TrimSpace(category) == "" {
		return subcategory
	}

	return category + shortcutPathSeparator + subcategory
}

// buildShortcutAccounts returns visible accounts which can hold an expense (no parent accounts with sub-accounts)
func buildShortcutAccounts(all []*models.Account) []*shortcutAccount {
	topLevel := make([]*models.Account, 0)
	children := make(map[int64][]*models.Account)

	for _, account := range all {
		if account.Deleted || account.Hidden {
			continue
		}

		if account.ParentAccountId == 0 {
			topLevel = append(topLevel, account)
		} else {
			children[account.ParentAccountId] = append(children[account.ParentAccountId], account)
		}
	}

	sort.SliceStable(topLevel, func(i, j int) bool {
		if topLevel[i].Category != topLevel[j].Category {
			return topLevel[i].Category < topLevel[j].Category
		}

		if topLevel[i].DisplayOrder != topLevel[j].DisplayOrder {
			return topLevel[i].DisplayOrder < topLevel[j].DisplayOrder
		}

		return topLevel[i].AccountId < topLevel[j].AccountId
	})

	result := make([]*shortcutAccount, 0)
	add := func(account *models.Account) {
		result = append(result, &shortcutAccount{
			Id:       account.AccountId,
			Name:     account.Name,
			Currency: account.Currency,
			FullName: fmt.Sprintf("%s (%s)", account.Name, account.Currency),
		})
	}

	for _, account := range topLevel {
		if account.Type == models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS {
			subs := children[account.AccountId]

			sort.SliceStable(subs, func(i, j int) bool {
				if subs[i].DisplayOrder != subs[j].DisplayOrder {
					return subs[i].DisplayOrder < subs[j].DisplayOrder
				}

				return subs[i].AccountId < subs[j].AccountId
			})

			for _, sub := range subs {
				add(sub)
			}
		} else {
			add(account)
		}
	}

	return result
}

func normalizeShortcutName(name string) string {
	parts := strings.Split(name, "/")

	for i := range parts {
		parts[i] = strings.Join(strings.Fields(parts[i]), " ")
	}

	return strings.ToLower(strings.Join(parts, shortcutPathSeparator))
}

// resolveShortcutCategory finds the category by full path, unique sub-category name or the name of a parent with exactly one sub-category; empty input selects the first one
func resolveShortcutCategory(categories []*shortcutCategory, input string) (*shortcutCategory, *errs.Error) {
	if len(categories) == 0 {
		return nil, errShortcutNoExpenseCategory
	}

	key := normalizeShortcutName(input)

	if key == "" {
		return categories[0], nil
	}

	for _, category := range categories {
		if normalizeShortcutName(category.FullName) == key {
			return category, nil
		}
	}

	var found *shortcutCategory

	for _, category := range categories {
		if normalizeShortcutName(category.Name) == key {
			if found != nil {
				return nil, errShortcutCategoryAmbiguous
			}

			found = category
		}
	}

	if found != nil {
		return found, nil
	}

	// a parent category name alone is accepted when the parent has exactly one visible sub-category
	for _, category := range categories {
		if normalizeShortcutName(category.ParentName) == key {
			if found != nil {
				return nil, errShortcutCategoryAmbiguous
			}

			found = category
		}
	}

	if found == nil {
		return nil, errShortcutCategoryNotFound
	}

	return found, nil
}

// resolveShortcutAccount finds the account by name with or without the currency suffix; empty input selects the default account or the first one
func resolveShortcutAccount(accounts []*shortcutAccount, input string, defaultAccountId int64) (*shortcutAccount, *errs.Error) {
	if len(accounts) == 0 {
		return nil, errShortcutNoAccount
	}

	key := normalizeShortcutName(input)

	if key == "" {
		if defaultAccountId > 0 {
			for _, account := range accounts {
				if account.Id == defaultAccountId {
					return account, nil
				}
			}
		}

		return accounts[0], nil
	}

	for _, account := range accounts {
		if normalizeShortcutName(account.FullName) == key {
			return account, nil
		}
	}

	var found *shortcutAccount

	for _, account := range accounts {
		if normalizeShortcutName(account.Name) == key {
			if found != nil {
				return nil, errShortcutAccountAmbiguous
			}

			found = account
		}
	}

	if found == nil {
		return nil, errShortcutAccountNotFound
	}

	return found, nil
}

// parseShortcutAmountValue parses the json value (string or number) of amount field
func parseShortcutAmountValue(value any) (int64, *errs.Error) {
	switch v := value.(type) {
	case nil:
		return 0, errShortcutAmountMissing
	case string:
		return parseShortcutAmount(v)
	case json.Number:
		return parseShortcutAmount(v.String())
	case float64:
		return parseShortcutAmount(strconv.FormatFloat(v, 'f', -1, 64))
	case int:
		return parseShortcutAmount(strconv.Itoa(v))
	case int64:
		return parseShortcutAmount(strconv.FormatInt(v, 10))
	default:
		return 0, errShortcutAmountFieldInvalid
	}
}

// parseShortcutAmount parses a textual amount like "12,50", "12.50", "1 234,56" or "1234" to minor units (x100)
func parseShortcutAmount(text string) (int64, *errs.Error) {
	text = strings.TrimSpace(text)

	if text == "" {
		return 0, errShortcutAmountMissing
	}

	var sb strings.Builder

	for _, r := range text {
		switch r {
		case ' ', ' ', ' ', ' ', '\'':
			continue
		}

		sb.WriteRune(r)
	}

	text = sb.String()
	negative := false

	if strings.HasPrefix(text, "-") {
		negative = true
		text = text[1:]
	} else if strings.HasPrefix(text, "+") {
		text = text[1:]
	}

	lastComma := strings.LastIndex(text, ",")
	lastDot := strings.LastIndex(text, ".")
	decimalIndex := -1

	if lastComma >= 0 && lastDot >= 0 {
		// both present: the last one is the decimal separator, the other one is a thousands separator
		decimalSep, thousandsSep := byte(','), "."

		if lastDot > lastComma {
			decimalSep, thousandsSep = '.', ","
		}

		if strings.Count(text, string(rune(decimalSep))) != 1 {
			return 0, errShortcutAmountInvalid
		}

		text = strings.ReplaceAll(text, thousandsSep, "")
		decimalIndex = strings.IndexByte(text, decimalSep)
	} else if lastComma >= 0 || lastDot >= 0 {
		sep := ","

		if lastDot >= 0 {
			sep = "."
		}

		if strings.Count(text, sep) != 1 {
			return 0, errShortcutAmountInvalid
		}

		decimalIndex = strings.Index(text, sep)
	}

	integerPart := text
	fractionPart := ""

	if decimalIndex >= 0 {
		integerPart = text[:decimalIndex]
		fractionPart = text[decimalIndex+1:]
	}

	if integerPart == "" && fractionPart == "" {
		return 0, errShortcutAmountInvalid
	}

	if !isAsciiDigits(integerPart) || !isAsciiDigits(fractionPart) {
		return 0, errShortcutAmountInvalid
	}

	fractionPart = strings.TrimRight(fractionPart, "0")

	if len(fractionPart) > 2 {
		return 0, errShortcutAmountTooPrecise
	}

	fractionPart = (fractionPart + "00")[:2]
	integerPart = strings.TrimLeft(integerPart, "0")

	if len(integerPart) > 15 {
		return 0, errShortcutAmountTooLarge
	}

	if integerPart == "" {
		integerPart = "0"
	}

	amount, err := strconv.ParseInt(integerPart+fractionPart, 10, 64)

	if err != nil || amount > models.MaximumTransactionAmount {
		return 0, errShortcutAmountTooLarge
	}

	if negative || amount <= 0 {
		return 0, errShortcutAmountNotPositive
	}

	return amount, nil
}

func isAsciiDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}

	return true
}

// formatShortcutExpenseMessage builds the Polish confirmation message
func formatShortcutExpenseMessage(amount int64, currency string, title string, categoryFullName string, accountName string) string {
	return fmt.Sprintf("Dodano wydatek: %d,%02d %s – %s (%s) z konta %s", amount/100, amount%100, currency, title, categoryFullName, accountName)
}
