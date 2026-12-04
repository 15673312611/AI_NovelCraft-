package service

import "testing"

func TestNovelVolumePlanCoversEveryChapterExactlyOnce(t *testing.T) {
	for _, tc := range []struct{ total, volumes int }{{10, 3}, {245, 3}, {300, 1}, {5, 5}} {
		ranges, err := PlanNovelVolumes(tc.total, tc.volumes)
		if err != nil || len(ranges) != tc.volumes {
			t.Fatalf("plan failed: %+v %v", tc, err)
		}
		next := 1
		for _, span := range ranges {
			if span.Start != next || span.End < span.Start {
				t.Fatalf("gap/overlap: %+v", ranges)
			}
			next = span.End + 1
		}
		if next != tc.total+1 {
			t.Fatalf("wrong total: %+v", ranges)
		}
	}
	for _, tc := range []struct{ total, volumes int }{{0, 1}, {10, 0}, {2, 3}} {
		if _, err := PlanNovelVolumes(tc.total, tc.volumes); err == nil {
			t.Fatalf("invalid plan accepted: %+v", tc)
		}
	}
}
