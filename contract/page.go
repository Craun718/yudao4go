package contract

// 分页默认值，对应 Java 的 PageParam。
const (
	DefaultPageNo   = 1
	DefaultPageSize = 10
	MaxPageSize     = 200
	// PageSizeNone 表示不分页（例如导出），仅供服务内部显式设置，请求参数校验不允许该值。
	PageSizeNone = -1
)

// PageParam 分页参数。
type PageParam struct {
	PageNo   int `json:"pageNo"`
	PageSize int `json:"pageSize"`
}

// NewPageParam 返回带默认值的分页参数。
func NewPageParam() PageParam {
	return PageParam{PageNo: DefaultPageNo, PageSize: DefaultPageSize}
}

// WithDefaults 把未设置（<=0 且不是 PageSizeNone）的字段补默认值。
func (p PageParam) WithDefaults() PageParam {
	if p.PageNo <= 0 {
		p.PageNo = DefaultPageNo
	}
	if p.PageSize == 0 || (p.PageSize < 0 && p.PageSize != PageSizeNone) {
		p.PageSize = DefaultPageSize
	}
	return p
}

// Validate 对齐 Java 的校验：页码 >= 1，每页条数 1..200。
func (p PageParam) Validate() error {
	if p.PageNo < 1 {
		return NewServiceError(BadRequest, "页码最小值为 1")
	}
	if p.PageSize < 1 {
		return NewServiceError(BadRequest, "每页条数最小值为 1")
	}
	if p.PageSize > MaxPageSize {
		return NewServiceError(BadRequest, "每页条数最大值为 200")
	}
	return nil
}

// Offset 返回 SQL 的偏移量；不分页时返回 0。
func (p PageParam) Offset() int {
	if p.PageSize == PageSizeNone {
		return 0
	}
	return (p.PageNo - 1) * p.PageSize
}

// Limit 返回 SQL 的 limit；不分页返回 -1，调用方自行处理。
func (p PageParam) Limit() int { return p.PageSize }

// PageResult 分页结果，对应 Java 的 PageResult。
type PageResult[T any] struct {
	List  []T   `json:"list"`
	Total int64 `json:"total"`
}

// NewPageResult 构造分页结果；list 为 nil 时输出空数组而非 null，对齐 Java 的 ArrayList 默认值。
func NewPageResult[T any](list []T, total int64) PageResult[T] {
	if list == nil {
		list = []T{}
	}
	return PageResult[T]{List: list, Total: total}
}

// EmptyPage 返回空分页结果。
func EmptyPage[T any]() PageResult[T] { return NewPageResult[T](nil, 0) }
