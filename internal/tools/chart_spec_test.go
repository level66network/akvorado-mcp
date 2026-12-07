package tools

import "testing"

func TestChartStacksWithOtherOnTop(t *testing.T) {
	flat := []int64{1, 1, 1}
	data := seriesOutput{Series: []series{
		{Values: map[string]string{"SrcCountry": "Other", "DstCountry": "Other"}, Points: flat},
		{Values: map[string]string{"SrcCountry": "DE", "DstCountry": "DE"}, Points: flat},
	}}
	data.Times = append(data.Times, data.Start, data.Start, data.Start)
	spec := chartSpec(data, chartInput{Dimensions: []string{"SrcCountry", "DstCountry"}})
	if !spec.Stacked || len(spec.Series) != 2 {
		t.Fatalf("spec = %+v", spec)
	}
	// Equal values of different dimensions both stay in the name.
	if spec.Series[0].Name != "DE / DE" || spec.Series[1].Name != "Other" {
		t.Errorf("series = %q, %q", spec.Series[0].Name, spec.Series[1].Name)
	}
}
