package rule

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Dataset limits.
const (
	MaxDatasetBytes = 5 << 20
	MaxDatasetRows  = 10000
	maxPageSizeCap  = 1000
)

// DatasetConfig tunes how a dataset rule answers list requests. Zero fields
// are replaced by defaults when the rule is saved (see normalize).
type DatasetConfig struct {
	PageParam     string   `json:"page_param"`
	SizeParam     string   `json:"size_param"`
	DefaultSize   int      `json:"default_size"`
	MaxSize       int      `json:"max_size"`
	SearchParam   string   `json:"search_param"`
	SearchFields  []string `json:"search_fields"`
	SortParam     string   `json:"sort_param"`
	Envelope      string   `json:"envelope"` // "default" or "bare"
	DataKey       string   `json:"data_key"`
	TotalKey      string   `json:"total_key"`
	PageKey       string   `json:"page_key"`
	SizeKey       string   `json:"size_key"`
	TotalPagesKey string   `json:"total_pages_key"`
	IDField       string   `json:"id_field"`

	// PaginationKey, when set, nests page/size/total/... under that key
	// instead of putting them next to the data key.
	PaginationKey string `json:"pagination_key"`
	HasNextKey    string `json:"has_next_key"`
	HasPrevKey    string `json:"has_prev_key"`
	// SortByParam names the query param holding the field(s) to sort by;
	// the sort param then carries the direction (asc or desc).
	SortByParam string `json:"sort_by_param"`
	// ParamAliases rewrites incoming query param names to field names,
	// e.g. {"statuses": "status"}; operator suffixes carry over.
	ParamAliases map[string]string `json:"param_aliases"`
	// ContainsFields lists fields where a plain ?field=value is a
	// case-insensitive contains match instead of equality.
	ContainsFields []string `json:"contains_fields"`
}

func distinct(keys []string) error {
	seen := map[string]bool{}
	for _, k := range keys {
		if seen[k] {
			return fmt.Errorf("dataset_config envelope keys must be distinct (%q repeats)", k)
		}
		seen[k] = true
	}
	return nil
}

var paramName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func def(s *string, v string) {
	if strings.TrimSpace(*s) == "" {
		*s = v
	}
}

// normalize fills defaults and checks ranges.
func (c *DatasetConfig) normalize() error {
	def(&c.PageParam, "page")
	def(&c.SizeParam, "size")
	def(&c.SearchParam, "q")
	def(&c.SortParam, "sort")
	def(&c.Envelope, "default")
	def(&c.DataKey, "data")
	def(&c.TotalKey, "total")
	def(&c.PageKey, "page")
	def(&c.SizeKey, "size")
	def(&c.TotalPagesKey, "total_pages")
	def(&c.IDField, "id")
	def(&c.HasNextKey, "has_next")
	def(&c.HasPrevKey, "has_prev")
	def(&c.SortByParam, "sort_by")
	if c.DefaultSize == 0 {
		c.DefaultSize = 10
	}
	if c.MaxSize == 0 {
		c.MaxSize = 100
	}
	if c.MaxSize < 1 || c.MaxSize > maxPageSizeCap {
		return fmt.Errorf("dataset_config.max_size must be between 1 and %d", maxPageSizeCap)
	}
	if c.DefaultSize < 1 || c.DefaultSize > c.MaxSize {
		return errors.New("dataset_config.default_size must be between 1 and max_size")
	}
	if c.Envelope != "default" && c.Envelope != "bare" {
		return errors.New("dataset_config.envelope must be default or bare")
	}
	params := map[string]string{"page_param": c.PageParam, "size_param": c.SizeParam, "search_param": c.SearchParam,
		"sort_param": c.SortParam, "sort_by_param": c.SortByParam}
	seen := map[string]string{}
	for _, name := range []string{"page_param", "size_param", "search_param", "sort_param", "sort_by_param"} {
		v := params[name]
		if !paramName.MatchString(v) {
			return fmt.Errorf("dataset_config.%s must use letters, digits, _, - or .", name)
		}
		if other, dup := seen[v]; dup {
			return fmt.Errorf("dataset_config.%s and %s must differ", name, other)
		}
		seen[v] = name
	}
	if c.Envelope == "default" {
		c.PaginationKey = strings.TrimSpace(c.PaginationKey)
		meta := []string{c.TotalKey, c.PageKey, c.SizeKey, c.TotalPagesKey, c.HasNextKey, c.HasPrevKey}
		var outer []string
		if c.PaginationKey == "" {
			outer = append([]string{c.DataKey}, meta...)
		} else {
			outer = []string{c.DataKey, c.PaginationKey}
			if err := distinct(meta); err != nil {
				return err
			}
		}
		if err := distinct(outer); err != nil {
			return err
		}
	}
	reserved := map[string]bool{c.PageParam: true, c.SizeParam: true, c.SearchParam: true, c.SortParam: true, c.SortByParam: true}
	for from, to := range c.ParamAliases {
		if !paramName.MatchString(from) {
			return fmt.Errorf("dataset_config.param_aliases key %q must use letters, digits, _, - or .", from)
		}
		if reserved[from] {
			return fmt.Errorf("dataset_config.param_aliases key %q is a reserved param (page, size, search, sort or sort_by)", from)
		}
		if strings.TrimSpace(to) == "" {
			return fmt.Errorf("dataset_config.param_aliases[%q] must be a non-empty field name", from)
		}
	}
	for i, f := range c.ContainsFields {
		if strings.TrimSpace(f) == "" {
			return fmt.Errorf("dataset_config.contains_fields[%d] must be a non-empty string", i)
		}
	}
	for i, f := range c.SearchFields {
		if strings.TrimSpace(f) == "" {
			return fmt.Errorf("dataset_config.search_fields[%d] must be a non-empty string", i)
		}
	}
	return nil
}

// validateDataset checks r.Dataset and r.DatasetConfig, fills defaults and sets r.DatasetSize.
func validateDataset(r *Rule) error {
	if len(r.Dataset) == 0 || string(r.Dataset) == "null" {
		r.Dataset = json.RawMessage("[]")
	}
	if len(r.Dataset) > MaxDatasetBytes {
		return fmt.Errorf("dataset must be at most %d MB", MaxDatasetBytes>>20)
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(r.Dataset, &rows); err != nil {
		return errors.New("dataset must be a JSON array of objects")
	}
	if len(rows) > MaxDatasetRows {
		return fmt.Errorf("dataset must have at most %d rows", MaxDatasetRows)
	}
	for i, row := range rows {
		if row == nil {
			return fmt.Errorf("dataset[%d] must be an object", i)
		}
	}
	r.DatasetSize = len(rows)
	return r.DatasetConfig.normalize()
}
