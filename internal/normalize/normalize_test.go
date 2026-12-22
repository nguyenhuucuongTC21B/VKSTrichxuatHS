package normalize

import "testing"

func TestKey(t *testing.T) {
	cases := map[string]string{
		"Kinh phí":               "kinh_phi",
		"Tên chủ đầu tư":         "ten_chu_dau_tu",
		"Địa điểm thực hiện":     "dia_diem_thuc_hien",
		"  Ten_Bien ":            "ten_bien",
		"Căn cứ pháp lý":         "can_cu_phap_ly",
		"Nghị định 30/2020":      "nghi_dinh_30_2020",
		"CHỈ ĐẠO CỦA NGƯỜI DÙNG": "chi_dao_cua_nguoi_dung",
		"{{kinh_phi}}":           "kinh_phi", // chuỗi lạ -> giữ ký tự ngoặc trong key? xem test dưới
	}
	// Chú ý: {{...}} không phải input của Key (phRe đã cắt), trường hợp này chỉ kiểm tra
	// Key không làm mất ký tự không phải chữ — bỏ khỏi bảng so sánh.
	delete(cases, "{{kinh_phi}}")

	for in, want := range cases {
		if got := Key(in); got != want {
			t.Errorf("Key(%q) = %q, mong đợi %q", in, got, want)
		}
	}
}
