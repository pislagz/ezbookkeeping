package api

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mayswind/ezbookkeeping/pkg/models"
)

func TestParseShortcutAmount_Valid(t *testing.T) {
	cases := map[string]int64{
		"12,50":    1250,
		"12.50":    1250,
		"12.5":     1250,
		"12,5":     1250,
		"1 234,56": 123456,
		"1 234,56": 123456,
		"1234":     123400,
		"  7 ":     700,
		"0,01":     1,
		",5":       50,
		"1.234,56": 123456,
		"1,234.56": 123456,
		"12,500":   1250,
		"+3":       300,
		"007":      700,
	}

	for input, expected := range cases {
		actual, err := parseShortcutAmount(input)
		assert.Nil(t, err, input)
		assert.Equal(t, expected, actual, input)
	}
}

func TestParseShortcutAmount_Invalid(t *testing.T) {
	for _, input := range []string{"", "  ", "abc", "1,2,3", "1.2.3", "12,345", "0,001", "0", "0,00", "-5", "1e3", "1,234.56.7", "--1", ",", "12 zl", "9999999999999999"} {
		_, err := parseShortcutAmount(input)
		assert.NotNil(t, err, input)
	}

	_, err := parseShortcutAmount("12,345")
	assert.Equal(t, errShortcutAmountTooPrecise, err)
	_, err = parseShortcutAmount("-5")
	assert.Equal(t, errShortcutAmountNotPositive, err)
}

func TestParseShortcutAmountValue(t *testing.T) {
	actual, err := parseShortcutAmountValue(12.5)
	assert.Nil(t, err)
	assert.Equal(t, int64(1250), actual)

	actual, err = parseShortcutAmountValue("12,50")
	assert.Nil(t, err)
	assert.Equal(t, int64(1250), actual)

	_, err = parseShortcutAmountValue(nil)
	assert.Equal(t, errShortcutAmountMissing, err)

	_, err = parseShortcutAmountValue(true)
	assert.Equal(t, errShortcutAmountFieldInvalid, err)

	_, err = parseShortcutAmountValue(12.345)
	assert.Equal(t, errShortcutAmountTooPrecise, err)

	actual, err = parseShortcutAmountValue(json.Number("7.5"))
	assert.Nil(t, err)
	assert.Equal(t, int64(750), actual)
}

func TestParseShortcutAmountValue_FromJsonBody(t *testing.T) {
	for body, expected := range map[string]int64{
		"{\"amount\": 12.5, \"title\": \"a\"}":         1250,
		"{\"amount\": 40, \"title\": \"a\"}":           4000,
		"{\"amount\": \"1 234,56\", \"title\": \"a\"}": 123456,
	} {
		var req models.ShortcutExpenseCreateRequest
		assert.Nil(t, json.Unmarshal([]byte(body), &req))
		actual, err := parseShortcutAmountValue(req.Amount)
		assert.Nil(t, err, body)
		assert.Equal(t, expected, actual, body)
	}
}

func testShortcutCategories() []*shortcutCategory {
	return buildShortcutCategories([]*models.TransactionCategory{
		{CategoryId: 1, Type: models.CATEGORY_TYPE_EXPENSE, Name: "Transport", DisplayOrder: 2},
		{CategoryId: 2, Type: models.CATEGORY_TYPE_EXPENSE, Name: "Jedzenie", DisplayOrder: 1},
		{CategoryId: 3, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 2, Name: "Kawiarnia", DisplayOrder: 2},
		{CategoryId: 4, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 2, Name: "Sklep", DisplayOrder: 1},
		{CategoryId: 5, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 1, Name: "Sklep", DisplayOrder: 1},
		{CategoryId: 6, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 1, Name: "Paliwo", DisplayOrder: 2},
		{CategoryId: 7, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 1, Name: "Ukryta", DisplayOrder: 3, Hidden: true},
		{CategoryId: 8, Type: models.CATEGORY_TYPE_INCOME, Name: "Pensja"},
		{CategoryId: 9, Type: models.CATEGORY_TYPE_INCOME, ParentCategoryId: 8, Name: "Premia"},
		{CategoryId: 10, Type: models.CATEGORY_TYPE_EXPENSE, Name: "Ukryty rodzic", DisplayOrder: 3, Hidden: true},
		{CategoryId: 11, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 10, Name: "Dziecko"},
	})
}

func TestBuildShortcutCategories(t *testing.T) {
	names := []string{}

	for _, c := range testShortcutCategories() {
		names = append(names, c.FullName)
	}

	assert.Equal(t, []string{"Jedzenie / Sklep", "Jedzenie / Kawiarnia", "Transport / Sklep", "Transport / Paliwo"}, names)
}

func TestBuildShortcutCategoryTree(t *testing.T) {
	tree := buildShortcutCategoryTree(testShortcutCategories())

	assert.Equal(t, []string{"Jedzenie", "Transport"}, tree.Categories)
	assert.Equal(t, map[string][]string{
		"Jedzenie":  {"Sklep", "Kawiarnia"},
		"Transport": {"Sklep", "Paliwo"},
	}, tree.Subcategories)

	empty := buildShortcutCategoryTree(nil)
	assert.Equal(t, []string{}, empty.Categories)
	assert.Equal(t, map[string][]string{}, empty.Subcategories)
}

func TestShortcutCategoryInput(t *testing.T) {
	assert.Equal(t, "Jedzenie", shortcutCategoryInput("Jedzenie", ""))
	assert.Equal(t, "Jedzenie", shortcutCategoryInput("Jedzenie", "  "))
	assert.Equal(t, "Jedzenie / Kawiarnia", shortcutCategoryInput("Jedzenie", "Kawiarnia"))
	assert.Equal(t, "Paliwo", shortcutCategoryInput("", "Paliwo"))

	c, err := resolveShortcutCategory(testShortcutCategories(), shortcutCategoryInput("transport", " sklep "))
	assert.Nil(t, err)
	assert.Equal(t, int64(5), c.Id)
}

func TestResolveShortcutCategory_ParentWithSingleSub(t *testing.T) {
	categories := buildShortcutCategories([]*models.TransactionCategory{
		{CategoryId: 1, Type: models.CATEGORY_TYPE_EXPENSE, Name: "Dom", DisplayOrder: 1},
		{CategoryId: 2, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 1, Name: "Rachunki", DisplayOrder: 1},
		{CategoryId: 3, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 1, Name: "Ukryta", DisplayOrder: 2, Hidden: true},
		{CategoryId: 4, Type: models.CATEGORY_TYPE_EXPENSE, Name: "Jedzenie", DisplayOrder: 2},
		{CategoryId: 5, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 4, Name: "Sklep", DisplayOrder: 1},
		{CategoryId: 6, Type: models.CATEGORY_TYPE_EXPENSE, ParentCategoryId: 4, Name: "Kawiarnia", DisplayOrder: 2},
	})

	c, err := resolveShortcutCategory(categories, "dom")
	assert.Nil(t, err)
	assert.Equal(t, int64(2), c.Id)

	_, err = resolveShortcutCategory(categories, "Jedzenie")
	assert.Equal(t, errShortcutCategoryAmbiguous, err)

	tree := buildShortcutCategoryTree(categories)
	assert.Equal(t, []string{"Dom", "Jedzenie"}, tree.Categories)
	assert.Equal(t, []string{"Rachunki"}, tree.Subcategories["Dom"])
}

func TestResolveShortcutCategory(t *testing.T) {
	categories := testShortcutCategories()

	c, err := resolveShortcutCategory(categories, "")
	assert.Nil(t, err)
	assert.Equal(t, int64(4), c.Id)

	c, err = resolveShortcutCategory(categories, "  jedzenie/kawiarnia ")
	assert.Nil(t, err)
	assert.Equal(t, int64(3), c.Id)

	c, err = resolveShortcutCategory(categories, "Transport / Sklep")
	assert.Nil(t, err)
	assert.Equal(t, int64(5), c.Id)

	c, err = resolveShortcutCategory(categories, " paliwo ")
	assert.Nil(t, err)
	assert.Equal(t, int64(6), c.Id)

	_, err = resolveShortcutCategory(categories, "Sklep")
	assert.Equal(t, errShortcutCategoryAmbiguous, err)

	_, err = resolveShortcutCategory(categories, "Ukryta")
	assert.Equal(t, errShortcutCategoryNotFound, err)

	_, err = resolveShortcutCategory(categories, "Dziecko")
	assert.Equal(t, errShortcutCategoryNotFound, err)

	_, err = resolveShortcutCategory(categories, "Pensja")
	assert.Equal(t, errShortcutCategoryNotFound, err)

	_, err = resolveShortcutCategory(nil, "")
	assert.Equal(t, errShortcutNoExpenseCategory, err)
}

func testShortcutAccounts() []*shortcutAccount {
	return buildShortcutAccounts([]*models.Account{
		{AccountId: 1, Category: models.ACCOUNT_CATEGORY_CASH, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "Gotówka", Currency: "PLN", DisplayOrder: 1},
		{AccountId: 2, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Type: models.ACCOUNT_TYPE_MULTI_SUB_ACCOUNTS, Name: "Bank", DisplayOrder: 1},
		{AccountId: 3, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, ParentAccountId: 2, Name: "Karta", Currency: "PLN", DisplayOrder: 2},
		{AccountId: 4, Category: models.ACCOUNT_CATEGORY_CHECKING_ACCOUNT, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, ParentAccountId: 2, Name: "Konto EUR", Currency: "EUR", DisplayOrder: 1},
		{AccountId: 5, Category: models.ACCOUNT_CATEGORY_CASH, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "Ukryte", Currency: "PLN", Hidden: true, DisplayOrder: 2},
		{AccountId: 6, Category: models.ACCOUNT_CATEGORY_CASH, Type: models.ACCOUNT_TYPE_SINGLE_ACCOUNT, Name: "Karta", Currency: "EUR", DisplayOrder: 3},
	})
}

func TestBuildShortcutAccounts(t *testing.T) {
	names := []string{}

	for _, a := range testShortcutAccounts() {
		names = append(names, a.FullName)
	}

	assert.Equal(t, []string{"Gotówka (PLN)", "Karta (EUR)", "Konto EUR (EUR)", "Karta (PLN)"}, names)
}

func TestResolveShortcutAccount(t *testing.T) {
	accounts := testShortcutAccounts()

	a, err := resolveShortcutAccount(accounts, "", 0)
	assert.Nil(t, err)
	assert.Equal(t, int64(1), a.Id)

	a, err = resolveShortcutAccount(accounts, "", 4)
	assert.Nil(t, err)
	assert.Equal(t, int64(4), a.Id)

	// default account unusable (hidden / parent) -> first
	a, err = resolveShortcutAccount(accounts, "", 5)
	assert.Nil(t, err)
	assert.Equal(t, int64(1), a.Id)

	a, err = resolveShortcutAccount(accounts, "gotówka", 0)
	assert.Nil(t, err)
	assert.Equal(t, int64(1), a.Id)

	a, err = resolveShortcutAccount(accounts, "Gotówka (pln)", 0)
	assert.Nil(t, err)
	assert.Equal(t, int64(1), a.Id)

	a, err = resolveShortcutAccount(accounts, "Karta (PLN)", 0)
	assert.Nil(t, err)
	assert.Equal(t, int64(3), a.Id)

	_, err = resolveShortcutAccount(accounts, "Karta", 0)
	assert.Equal(t, errShortcutAccountAmbiguous, err)

	_, err = resolveShortcutAccount(accounts, "Ukryte", 0)
	assert.Equal(t, errShortcutAccountNotFound, err)

	_, err = resolveShortcutAccount(accounts, "Bank", 0)
	assert.Equal(t, errShortcutAccountNotFound, err)

	_, err = resolveShortcutAccount(nil, "", 0)
	assert.Equal(t, errShortcutNoAccount, err)
}

func TestFormatShortcutExpenseMessage(t *testing.T) {
	assert.Equal(t, "Dodano wydatek: 12,50 PLN – Kawa (Jedzenie / Kawiarnia) z konta Gotówka",
		formatShortcutExpenseMessage(1250, "PLN", "Kawa", "Jedzenie / Kawiarnia", "Gotówka"))
	assert.Equal(t, "Dodano wydatek: 0,05 PLN – x (A / B) z konta C", formatShortcutExpenseMessage(5, "PLN", "x", "A / B", "C"))
}
