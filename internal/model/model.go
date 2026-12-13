package model

// Currency is a supported currency with a manual/synced exchange rate to CNY.
type Currency struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Symbol    string  `json:"symbol"`
	RateToCNY float64 `json:"rateToCny"`
	UpdatedAt string  `json:"updatedAt"`
	IsBase    bool    `json:"isBase"`
}

// Image is a picture attached to an item.
type Image struct {
	ID        int64  `json:"id"`
	ItemID    int64  `json:"itemId"`
	Filename  string `json:"filename"`
	Sort      int    `json:"sort"`
	IsPrimary bool   `json:"isPrimary"`
	URL       string `json:"url"`
}

// Payment is one money movement/obligation belonging to an item.
type Payment struct {
	ID           int64   `json:"id"`
	ItemID       int64   `json:"itemId"`
	Kind         string  `json:"kind"` // deposit | balance | shipping | other
	Label        string  `json:"label"`
	Amount       float64 `json:"amount"`
	Currency     string  `json:"currency"`
	RateSnapshot float64 `json:"rateSnapshot"`
	DueDate      string  `json:"dueDate"`  // YYYY-MM-DD, empty if none
	PaidDate     string  `json:"paidDate"` // YYYY-MM-DD, empty if unpaid
	Status       string  `json:"status"`   // unpaid | paid
	Note         string  `json:"note"`
	CreatedAt    string  `json:"createdAt"`

	// Computed by the service layer.
	AmountCNY     float64 `json:"amountCny"`     // using the stored snapshot rate
	AmountCNYLive float64 `json:"amountCnyLive"` // using the current currency rate
	EffectiveDue  string  `json:"effectiveDue"`  // release-aware overdue date
	Delayed       bool    `json:"delayed"`
	DateMissing   bool    `json:"dateMissing"` // no actual shipping date yet
}

// ItemMoney is the aggregated money view of one item, always in CNY.
type ItemMoney struct {
	OfficialCNY        float64 `json:"officialCny"`
	Paid               float64 `json:"paid"`
	Unpaid             float64 `json:"unpaid"`
	OutstandingBalance float64 `json:"outstandingBalance"`
	DepositPaid        float64 `json:"depositPaid"`
	BalancePaid        float64 `json:"balancePaid"`
	ShippingPaid       float64 `json:"shippingPaid"`
	OtherPaid          float64 `json:"otherPaid"`
	Total              float64 `json:"total"`
	Progress           float64 `json:"progress"`
	NextDue            string  `json:"nextDue"`
	Overdue            bool    `json:"overdue"`
	OverdueAmount      float64 `json:"overdueAmount"`
	Delayed            bool    `json:"delayed"`
	DateMissing        bool    `json:"dateMissing"`
	DelayedAmount      float64 `json:"delayedAmount"`
	UnpaidCount        int     `json:"unpaidCount"`
	PaymentCount       int     `json:"paymentCount"`
	RateMode           string  `json:"rateMode"`
}

// Item is a collectible.
type Item struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	IP               string  `json:"ip"`
	Brand            string  `json:"brand"`
	Category         string  `json:"category"`
	Scale            string  `json:"scale"`
	Qty              int     `json:"qty"`
	OfficialPrice    float64 `json:"officialPrice"`
	OfficialCurrency string  `json:"officialCurrency"`
	Channel          string  `json:"channel"`
	OrderNo          string  `json:"orderNo"`
	PreorderDate     string  `json:"preorderDate"`
	ReleaseDate      string  `json:"releaseDate"`
	ActualShipDate   string  `json:"actualShipDate"`
	ArrivalDate      string  `json:"arrivalDate"`
	Status           string  `json:"status"`
	PurchaseType     string  `json:"purchaseType"`
	Note             string  `json:"note"`
	Tags             string  `json:"tags"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`

	Cover    string    `json:"cover"`
	Images   []Image   `json:"images"`
	Payments []Payment `json:"payments"`
	Money    ItemMoney `json:"money"`
}

// ItemFilter narrows down an item list query.
type ItemFilter struct {
	Q            string
	Status       string
	Brand        string
	IP           string
	Category     string
	Scale        string
	Channel      string
	Tag          string
	PurchaseType string
	PriceMin     float64 // CNY; zero means unbounded
	PriceMax     float64 // CNY; zero means unbounded
	DateField    string  // preorder | release | actualShip | arrival | created
	DateFrom     string  // YYYY-MM-DD
	DateTo       string  // YYYY-MM-DD
	Sort         string  // updated | created | name | price
}

// Settings is the user-configurable application state.
type Settings struct {
	RateMode       string   `json:"rateMode"`       // current | snapshot
	ScreenshotMode string   `json:"screenshotMode"` // system | custom
	VerboseLog     bool     `json:"verboseLog"`
	LANEnabled     bool     `json:"lanEnabled"`
	LANPort        int      `json:"lanPort"`
	LANToken       string   `json:"lanToken"`
	DataDir        string   `json:"dataDir"`
	Version        string   `json:"version"`
	RatesUpdatedAt string   `json:"ratesUpdatedAt"`
	LANURLs        []string `json:"lanUrls"`
	LANError       string   `json:"lanError"`
}

// Totals summarises the whole collection in CNY.
type Totals struct {
	Outstanding         float64 `json:"outstanding"`
	OutstandingBalance  float64 `json:"outstandingBalance"`
	Overdue             float64 `json:"overdue"`
	Delayed             float64 `json:"delayed"`
	DelayedUndated      float64 `json:"delayedUndated"`
	ThisMonth           float64 `json:"thisMonth"`
	Next30              float64 `json:"next30"`
	Next60              float64 `json:"next60"`
	Next90              float64 `json:"next90"`
	DepositPaid         float64 `json:"depositPaid"`
	BalancePaid         float64 `json:"balancePaid"`
	ShippingPaid        float64 `json:"shippingPaid"`
	OtherPaid           float64 `json:"otherPaid"`
	PaidTotal           float64 `json:"paidTotal"`
	TotalCost           float64 `json:"totalCost"`
	ItemCount           int     `json:"itemCount"`
	UnpaidItemCount     int     `json:"unpaidItemCount"`
	UnrecordedCount     int     `json:"unrecordedCount"`
	BalanceMissingCount int     `json:"balanceMissingCount"`
	OverdueCount        int     `json:"overdueCount"`
	UnpaidCount         int     `json:"unpaidCount"`
	DelayedCount        int     `json:"delayedCount"`
}

// MonthBucket is one month of outstanding payments.
type MonthBucket struct {
	Month   string  `json:"month"` // YYYY-MM
	Count   int     `json:"count"`
	Amount  float64 `json:"amount"`
	Overdue bool    `json:"overdue"`
}

// DueRow is one outstanding payment shown in lists.
type DueRow struct {
	PaymentID      int64   `json:"paymentId"`
	ItemID         int64   `json:"itemId"`
	ItemName       string  `json:"itemName"`
	Brand          string  `json:"brand"`
	IP             string  `json:"ip"`
	Kind           string  `json:"kind"`
	Label          string  `json:"label"`
	Currency       string  `json:"currency"`
	Amount         float64 `json:"amount"`
	AmountCNY      float64 `json:"amountCny"`
	DueDate        string  `json:"dueDate"`
	OriginalDue    string  `json:"originalDue"`
	ReleaseDate    string  `json:"releaseDate"`
	ActualShipDate string  `json:"actualShipDate"`
	Days           int     `json:"days"`
	ItemStatus     string  `json:"itemStatus"`
	Cover          string  `json:"cover"`
	Delayed        bool    `json:"delayed"`
	DateMissing    bool    `json:"dateMissing"`
}

// GroupRow is an aggregated bucket for distribution charts.
type GroupRow struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Amount  float64 `json:"amount"`
	Count   int     `json:"count"`
	Percent float64 `json:"percent"`
}

// ItemRow is a compact item row for ranking lists.
type ItemRow struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Brand       string  `json:"brand"`
	IP          string  `json:"ip"`
	Status      string  `json:"status"`
	Cover       string  `json:"cover"`
	Paid        float64 `json:"paid"`
	Outstanding float64 `json:"outstanding"`
	NextDue     string  `json:"nextDue"`
	Overdue     bool    `json:"overdue"`
	Delayed     bool    `json:"delayed"`
	DateMissing bool    `json:"dateMissing"`
}

// Stats is the payload of the balance dashboard.
type Stats struct {
	GeneratedAt string        `json:"generatedAt"`
	Today       string        `json:"today"`
	RateMode    string        `json:"rateMode"`
	Totals      Totals        `json:"totals"`
	Months      []MonthBucket `json:"months"`
	Overdue     []DueRow      `json:"overdue"`
	Upcoming    []DueRow      `json:"upcoming"`
	Delayed     []DueRow      `json:"delayed"`
	ByBrand     []GroupRow    `json:"byBrand"`
	ByIP        []GroupRow    `json:"byIp"`
	ByCategory  []GroupRow    `json:"byCategory"`
	ByKind      []GroupRow    `json:"byKind"`
	Composition []GroupRow    `json:"composition"`
	TopItems    []ItemRow     `json:"topItems"`
	Missing     []ItemRow     `json:"missing"`
}

// Facets are the distinct values available for filtering.
type Facets struct {
	Brands     []string `json:"brands"`
	IPs        []string `json:"ips"`
	Categories []string `json:"categories"`
	Scales     []string `json:"scales"`
	Channels   []string `json:"channels"`
	Tags       []string `json:"tags"`
}

// Meta bundles the static dictionaries used by the UI.
type Meta struct {
	Statuses      []Option   `json:"statuses"`
	PurchaseTypes []Option   `json:"purchaseTypes"`
	Categories    []string   `json:"categories"`
	PaymentKinds  []Option   `json:"paymentKinds"`
	Currencies    []Currency `json:"currencies"`
	RateModes     []Option   `json:"rateModes"`
}

// Option is a key/label pair for selects.
type Option struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

var Statuses = []Option{
	{Key: "preorder", Label: "预订中"},
	{Key: "balance_missing", Label: "待补尾款"},
	{Key: "balance_due", Label: "待付尾款"},
	{Key: "full_due", Label: "待付全款"},
	{Key: "balance_paid", Label: "已付尾款待发货"},
	{Key: "full_paid", Label: "已付全款待发货"},
	{Key: "shipping", Label: "运输中"},
	{Key: "arrived", Label: "已到货"},
	{Key: "sold", Label: "已出"},
	{Key: "cancelled", Label: "已取消"},
}

var Categories = []string{"手办", "雕像", "模型", "卡牌", "徽章/挂件", "画集/设定集", "其他"}

var PurchaseTypes = []Option{
	{Key: "preorder", Label: "预售"},
	{Key: "instock", Label: "现货"},
}

// PurchaseTypeLabel returns the Chinese label for a purchase type.
func PurchaseTypeLabel(key string) string {
	for _, p := range PurchaseTypes {
		if p.Key == key {
			return p.Label
		}
	}
	return key
}

var PaymentKinds = []Option{
	{Key: "deposit", Label: "定金"},
	{Key: "balance", Label: "尾款"},
	{Key: "shipping", Label: "运费"},
	{Key: "other", Label: "其他"},
}

var RateModes = []Option{
	{Key: "current", Label: "未付款按当前汇率"},
	{Key: "snapshot", Label: "未付款按录入快照"},
}

// StatusLabel returns the Chinese label for a status key.
func StatusLabel(key string) string {
	for _, s := range Statuses {
		if s.Key == key {
			return s.Label
		}
	}
	return key
}

// NormalizeStatus falls back to "preorder" for unknown values.
func NormalizeStatus(key string) string {
	for _, s := range Statuses {
		if s.Key == key {
			return key
		}
	}
	return "preorder"
}

// NormalizeKind falls back to "balance" for unknown payment kinds.
func NormalizeKind(key string) string {
	for _, k := range PaymentKinds {
		if k.Key == key {
			return key
		}
	}
	return "balance"
}

// KindLabel returns the Chinese label for a payment kind.
func KindLabel(key string) string {
	for _, k := range PaymentKinds {
		if k.Key == key {
			return k.Label
		}
	}
	return key
}
