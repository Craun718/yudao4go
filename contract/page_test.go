package contract

import (
	"encoding/json"
	"testing"
)

func TestPageParamDefaultsAndValidate(t *testing.T) {
	p := PageParam{}.WithDefaults()
	if p.PageNo != 1 || p.PageSize != 10 {
		t.Fatalf("%+v", p)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []PageParam{{0, 10}, {1, 0}, {1, 201}, {1, PageSizeNone}} {
		if bad.Validate() == nil {
			t.Errorf("%+v should be invalid", bad)
		}
	}
	if (PageParam{PageNo: 1, PageSize: PageSizeNone}).WithDefaults().PageSize != PageSizeNone {
		t.Fatal("PageSizeNone must be preserved")
	}
}

func TestPageParamOffset(t *testing.T) {
	if got := (PageParam{3, 20}).Offset(); got != 40 {
		t.Fatal(got)
	}
	if got := (PageParam{3, PageSizeNone}).Offset(); got != 0 {
		t.Fatal(got)
	}
}

func TestPageResultNilListIsEmptyArray(t *testing.T) {
	b, _ := json.Marshal(EmptyPage[int]())
	if string(b) != `{"list":[],"total":0}` {
		t.Fatal(string(b))
	}
}
