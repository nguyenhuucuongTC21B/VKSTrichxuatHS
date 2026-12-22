package extractor

import "testing"

func TestParseFieldsValid(t *testing.T) {
	raw := `[{"name":"Tên chủ đầu tư","key":"Chu Dau Tu","description":"ghi trên thể thức"},{"name":"Kinh phí","key":"kinh_phi","description":""},{"name":"Tên chủ đầu tư","key":"chu_dau_tu","description":"trùng"}]`
	fields, err := ParseFields(raw)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(fields) != 2 {
		t.Fatalf("mong đợi 2 trường sau khi khử trùng, được %d", len(fields))
	}
	if fields[0].Key != "chu_dau_tu" {
		t.Fatalf("key chưa chuẩn hoá: %s", fields[0].Key)
	}
}

func TestParseFieldsWrapped(t *testing.T) {
	raw := `{"fields":[{"name":"Địa điểm","key":"","description":""}]}`
	fields, err := ParseFields(raw)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if len(fields) != 1 || fields[0].Key != "dia_diem" {
		t.Fatalf("fields=%+v", fields)
	}
}

func TestParseFieldsInvalid(t *testing.T) {
	if _, err := ParseFields("không phải JSON"); err == nil {
		t.Fatal("phải báo lỗi")
	}
	if _, err := ParseFields("[]"); err == nil {
		t.Fatal("danh sách rỗng phải báo lỗi")
	}
}

func TestParseRecord(t *testing.T) {
	raw := `{"Chu_Dau_Tu":"UBND xã A","kinh_phi":12500000000,"scan":true,"thieu":""}`
	fields := []Field{
		{Name: "Chủ đầu tư", Key: "chu_dau_tu"},
		{Name: "Kinh phí", Key: "kinh_phi"},
		{Name: "Bảo hành", Key: "bao_hanh"},
	}
	rec, err := ParseRecord(raw, fields)
	if err != nil {
		t.Fatalf("lỗi: %v", err)
	}
	if rec["chu_dau_tu"] != "UBND xã A" {
		t.Fatalf("chu_dau_tu=%q", rec["chu_dau_tu"])
	}
	if rec["kinh_phi"] != "12500000000" {
		t.Fatalf("kinh_phi=%q", rec["kinh_phi"])
	}
	if rec["bao_hanh"] != "" {
		t.Fatalf("key thiếu phải rỗng: %q", rec["bao_hanh"])
	}
}

func TestTrimMiddle(t *testing.T) {
	s := ""
	for i := 0; i < 1000; i++ {
		s += "dòng dữ liệu số " + string(rune('a'+i%26)) + "\n"
	}
	out := TrimMiddle(s, 200)
	if len([]rune(out)) > 210 {
		t.Fatalf("không cắt: %d", len([]rune(out)))
	}
	if !containsAny(out, "đã lược bớt") {
		t.Fatalf("thiếu ghi chú cắt: %q", out[len(out)-60:])
	}
}

func containsAny(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
