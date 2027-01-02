package anousith

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

const branchQuery = `query Branches($limit: Int, $skip: Int, $orderBy: OrderByInput, $where: BranchWhereInput) {
  branches(limit: $limit, skip: $skip, orderBy: $orderBy, where: $where) {
    data {
      branch_name
      id_branch
      branch_address
      branch_code
      mainBranches
      address_info
      provinceID {
        id_state
        provinceName
      }
      districtName
      public
    }
  }
}`
const provinceQuery = `query Provinces($where: ProvinceWhereInput, $orderBy: OrderByInput, $skip: Int, $limit: Int) {
  provinces(where: $where, orderBy: $orderBy, skip: $skip, limit: $limit) {
    data {
      id_state
      provinceName
      provinceCode
      province_map_lat
      province_map_lng
      addressInfo
      section
    }
  }
}`

// The first page omits skip, matching the provider's original request. Page
// continuations include an offset, without changing the GraphQL document.
type lookupVariables struct {
	Where any `json:"where"`
	Limit int `json:"limit,omitempty"`
	Skip  int `json:"skip,omitempty"`
}
type categoryWhere struct {
	ProviderID string `json:"providerId"`
	IsExtra    int    `json:"isExtra"`
}
type villageWhere struct {
	StatusGlobal string `json:"status_global"`
	StatusRoute  string `json:"status_route"`
	IsDeleted    int    `json:"isDeleted"`
}
type requestedWhere struct {
	CustomerID json.Number `json:"customerId"`
	ItemStatus string      `json:"itemStatus"`
	From       string      `json:"createdDate_gte"`
	To         string      `json:"createdDate_lt"`
}

type Location struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Code       string          `json:"code,omitempty"`
	Address    string          `json:"address,omitempty"`
	District   string          `json:"district,omitempty"`
	ProvinceID string          `json:"provinceId,omitempty"`
	Province   string          `json:"province,omitempty"`
	Source     json.RawMessage `json:"source,omitempty"`
}

// PublicSnapshot drops duplicate raw fields from normal API responses, while the database keeps source evidence.
func (d Directory) PublicSnapshot() Directory {
	d.Branches = append([]Location(nil), d.Branches...)
	d.Provinces = append([]Location(nil), d.Provinces...)
	for i := range d.Branches {
		d.Branches[i].Source = nil
	}
	for i := range d.Provinces {
		d.Provinces[i].Source = nil
	}
	if d.Branches == nil {
		d.Branches = []Location{}
	}
	if d.Provinces == nil {
		d.Provinces = []Location{}
	}
	return d
}

type Directory struct {
	FetchedAt  time.Time  `json:"fetchedAt"`
	Categories []Category `json:"categories"`
	Village    *Village   `json:"village,omitempty"`

	Provinces []Location `json:"provinces"`
	Branches  []Location `json:"branches"`
}

func scalar(v any) string {
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case json.Number:
		return s.String()
	}
	return ""
}
func (c Client) locations(ctx context.Context, token string, branch bool) ([]Location, error) {
	op, query, key, limit := "Provinces", provinceQuery, "provinces", 25
	where := map[string]int{}
	if branch {
		op, query, key, limit = "Branches", branchQuery, "branches", 50
		where["public"] = 1
	}
	result := []Location{}
	seen := map[string]bool{}
	for skip := 0; skip < 10000; skip += limit {
		var response map[string]json.RawMessage
		if e := c.call(ctx, op, query, token, lookupVariables{Where: where, Limit: limit, Skip: skip}, &response); e != nil {
			return nil, e
		}
		var page struct{ Data []map[string]any }
		decoder := json.NewDecoder(strings.NewReader(string(response[key])))
		decoder.UseNumber()
		if decoder.Decode(&page) != nil || page.Data == nil || len(page.Data) > limit {
			return nil, Unavailable
		}
		added := 0
		for _, row := range page.Data {
			loc := Location{ID: scalar(row["id_state"]), Name: scalar(row["provinceName"]), Code: scalar(row["provinceCode"]), Address: scalar(row["addressInfo"])}
			if branch {
				pub := row["public"]
				if pub != nil && pub != true && scalar(pub) != "1" {
					continue
				}
				province, _ := row["provinceID"].(map[string]any)
				loc = Location{ID: scalar(row["id_branch"]), Name: scalar(row["branch_name"]), Code: scalar(row["branch_code"]), Address: scalar(row["branch_address"]), District: scalar(row["districtName"]), ProvinceID: scalar(province["id_state"]), Province: scalar(province["provinceName"])}
				if loc.Address == "" {
					loc.Address = scalar(row["address_info"])
				}
			}
			if loc.ID == "" || len(loc.ID) > 100 || loc.Name == "" || seen[loc.ID] {
				continue
			}
			// Preserve the verified public GraphQL shape (including nested provinceID).
			// Only the requested public fields are stored, never arbitrary response fields.
			fields := []string{"id_state", "provinceName", "provinceCode", "province_map_lat", "province_map_lng", "addressInfo", "section"}
			if branch {
				fields = []string{"id_branch", "branch_name", "branch_address", "branch_code", "mainBranches", "address_info", "provinceID", "districtName", "public"}
			}
			source := map[string]any{}
			for _, key := range fields {
				if v, ok := row[key]; ok {
					source[key] = v
				}
			}
			if branch {
				if p, ok := source["provinceID"].(map[string]any); ok {
					nested := map[string]any{}
					for _, k := range []string{"id_state", "provinceName"} {
						if value, exists := p[k]; exists {
							nested[k] = value
						}
					}
					source["provinceID"] = nested
				}
			}
			raw, err := json.Marshal(source)
			if err != nil {
				return nil, err
			}
			loc.Source = raw
			seen[loc.ID] = true
			added++
			result = append(result, loc)
		}
		if len(page.Data) < limit {
			return result, nil
		}
		if added == 0 {
			return nil, Unavailable
		}
	}
	return nil, Unavailable
}
func (c Client) Directory(ctx context.Context, token string) (Directory, error) {
	var d Directory
	if token == "" {
		return d, Unauthorized
	}
	var e error
	d.Provinces, e = c.locations(ctx, token, false)
	if e != nil {
		return Directory{}, e
	}
	d.Branches, e = c.locations(ctx, token, true)
	if e != nil {
		return Directory{}, e
	}
	if len(d.Branches) == 0 || len(d.Provinces) == 0 {
		return Directory{}, Unavailable
	}
	names := map[string]string{}
	for _, p := range d.Provinces {
		names[p.ID] = p.Name
	}
	for i, b := range d.Branches {
		if name := names[b.ProvinceID]; name != "" {
			d.Branches[i].Province = name
		}
	}
	d.Categories, e = c.categories(ctx, token)
	if e != nil {
		return Directory{}, e
	}
	d.Village, e = c.village(ctx, token)
	if e != nil {
		return Directory{}, e
	}
	d.FetchedAt = time.Now().UTC()
	return d, nil
}

const categoryQuery = `query ItemCategory($skip: Int, $limit: Int, $orderBy: OrderByInput, $where: ItemCategoryWhereInput) {
  itemCategory(skip: $skip, limit: $limit, orderBy: $orderBy, where: $where) {
    total
    data {
      _id
      title
      icon
      packagePrice
    }
  }
}`
const villageQuery = `query DeliveryRouteVillage($where: DeliveryRouteVillageWhereInput, $skip: Int, $limit: Int) {
  deliveryRouteVillage(where: $where, skip: $skip, limit: $limit) {
    total
    data {
      _id
      price
      description
    }
  }
}`

// Match the verified provider query. Only identity and verification are decoded; bank/contact data is never stored or returned.
const verificationQuery = `query Customers($where: CustomerWhereInput, $orderBy: OrderByInput, $skip: Int, $limit: Int) {
  customers(where: $where, orderBy: $orderBy, skip: $skip, limit: $limit) {
    data {
      id_list
      Bank_KIP
      BANK_THB
      BANK_USD
      isVerify
      contact_info
    }
  }
}`

type Category struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	PackagePrice *float64 `json:"packagePrice"`
}
type Village struct {
	ID          string   `json:"id"`
	Price       *float64 `json:"price"`
	Description string   `json:"description"`
}

func reference(n *json.Number) *float64 {
	if n == nil {
		return nil
	}
	v, e := n.Float64()
	if e != nil || v < 0 {
		return nil
	}
	return &v
}
func (c Client) categories(ctx context.Context, token string) ([]Category, error) {
	seen := map[string]bool{}
	result := []Category{}
	for skip := 0; skip < 50000; {
		var r struct {
			ItemCategory struct {
				Total *int
				Data  []struct {
					ID           json.Number `json:"_id"`
					Title        string
					PackagePrice *json.Number
				}
			}
		}
		e := c.call(ctx, "ItemCategory", categoryQuery, token, lookupVariables{Where: categoryWhere{ProviderID: "1", IsExtra: 1}, Limit: 500, Skip: skip}, &r)
		if e != nil {
			return nil, e
		}
		page := r.ItemCategory
		if page.Data == nil || len(page.Data) > 500 {
			return nil, Unavailable
		}
		before := len(result)
		for _, item := range page.Data {
			id := item.ID.String()
			if id == "" || item.Title == "" || seen[id] {
				continue
			}
			result = append(result, Category{id, item.Title, reference(item.PackagePrice)})
			seen[id] = true
		}
		skip += len(page.Data)
		if len(page.Data) > 0 && before == len(result) {
			return nil, Unavailable
		}
		if page.Total != nil && skip >= *page.Total || page.Total == nil && len(page.Data) < 500 {
			return result, nil
		}
		if len(result) == before {
			return nil, Unavailable
		}
	}
	return nil, Unavailable
}
func (c Client) village(ctx context.Context, token string) (*Village, error) {
	var r struct {
		DeliveryRouteVillage *struct {
			Data []struct {
				ID          json.Number `json:"_id"`
				Price       *json.Number
				Description string
			}
		}
	}
	e := c.call(ctx, "DeliveryRouteVillage", villageQuery, token, lookupVariables{Where: villageWhere{StatusGlobal: "GLOBAL", StatusRoute: "SEND_TO_DESTINATION", IsDeleted: 0}, Limit: 1}, &r)
	if e != nil {
		return nil, e
	}
	if r.DeliveryRouteVillage == nil || r.DeliveryRouteVillage.Data == nil {
		return nil, Unavailable
	}
	if len(r.DeliveryRouteVillage.Data) == 0 {
		return nil, nil
	}
	item := r.DeliveryRouteVillage.Data[0]
	return &Village{item.ID.String(), reference(item.Price), item.Description}, nil
}

// Verification and COD readiness use the same merchant-scoped request.
// Bank details are never returned to the caller or persisted.
func (c Client) merchantVerification(ctx context.Context, token, merchant string) (bool, bool, error) {
	var out struct {
		Customers struct {
			Data []struct {
				ID       json.Number `json:"id_list"`
				IsVerify any
				BankKIP  string `json:"Bank_KIP"`
			}
		}
	}
	if merchant == "" || token == "" {
		return false, false, Unauthorized
	}
	e := c.call(ctx, "Customers", verificationQuery, token, lookupVariables{Where: map[string]any{"id_list": json.Number(merchant)}, Limit: 1}, &out)
	if e != nil {
		return false, false, e
	}
	if len(out.Customers.Data) != 1 || out.Customers.Data[0].ID.String() != merchant {
		return false, false, Unavailable
	}
	customer := out.Customers.Data[0]
	switch customer.IsVerify {
	case true, "1", float64(1), "true", "PASS":
		return true, strings.TrimSpace(customer.BankKIP) != "", nil
	case false, "0", float64(0), "false", "NOT_RQUEST", "NOT_REQUEST":
		return false, false, nil
	}
	return false, false, Unavailable
}
func (c Client) Verified(ctx context.Context, token, merchant string) (bool, error) {
	verified, _, e := c.merchantVerification(ctx, token, merchant)
	return verified, e
}
func (c Client) CODReady(ctx context.Context, token, merchant string) (bool, error) {
	verified, hasKIP, e := c.merchantVerification(ctx, token, merchant)
	return verified && hasKIP, e
}

type Parcel struct {
	ID       string `json:"id"`
	Tracking string `json:"trackingId"`
}

const requestedQuery = `query ItemsFinalCustomers($where: ItemFinalCustomerWhereInput) {
  itemsFinalCustomers(where: $where) {
    total
    data {
      _id
      trackingId
    }
  }
}`

func (c Client) Requested(ctx context.Context, token, merchant string, date time.Time) ([]Parcel, error) {
	return c.requestedRange(ctx, token, merchant, date, date)
}

// Use the exact merchant web request. It returns only parcel ID and tracking,
// not a verified receiver, COD amount, or merchant identity field.
func (c Client) requestedRange(ctx context.Context, token, merchant string, from, through time.Time) ([]Parcel, error) {
	var r struct {
		ItemsFinalCustomers struct {
			Total *int
			Data  []struct {
				ID       json.RawMessage `json:"_id"`
				Tracking string          `json:"trackingId"`
			}
		}
	}
	if merchant == "" || token == "" {
		return nil, Unauthorized
	}
	where := requestedWhere{CustomerID: json.Number(merchant), ItemStatus: "REQUESTED", From: from.Format(time.DateOnly), To: through.AddDate(0, 0, 1).Format(time.DateOnly)}
	if e := c.call(ctx, "ItemsFinalCustomers", requestedQuery, token, lookupVariables{Where: where}, &r); e != nil {
		return nil, e
	}
	page := r.ItemsFinalCustomers
	if page.Total == nil || page.Data == nil || *page.Total != len(page.Data) {
		return nil, Unavailable
	}
	result := []Parcel{}
	for _, row := range page.Data {
		var value any
		decoder := json.NewDecoder(strings.NewReader(string(row.ID)))
		decoder.UseNumber()
		if decoder.Decode(&value) != nil || scalar(value) == "" {
			return nil, Unavailable
		}
		result = append(result, Parcel{scalar(value), row.Tracking})
	}
	return result, nil
}

// Next-day domestic form excludes Thailand origin/destination (Nong Khai id 35).
func IsDomesticProvince(id, name string) bool {
	return id != "" && id != "35" && !strings.HasPrefix(strings.TrimSpace(name), "จังหวัด")
}
