/*
Copyright © 2020 Christian González Di Antonio christian@slashdevops.com

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
package metrics

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
)

type mockGetMetricDataAPI func(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)

func (m mockGetMetricDataAPI) GetMetricData(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	return m(ctx, params, optFns...)
}

func TestFetch(t *testing.T) {
	newest, oldest := time.Unix(600, 0), time.Unix(300, 0)
	errAPI := errors.New("throttled")

	// The key is the token of the request, empty in the first one
	type pages map[string]*cloudwatch.GetMetricDataOutput

	testCases := []struct {
		name    string
		pages   pages
		want    Data
		wantErr error
	}{
		{
			name: "one page",
			pages: pages{"": {
				Messages:          []types.MessageData{{Value: aws.String("hello")}},
				MetricDataResults: []types.MetricDataResult{{Id: aws.String("m1"), Values: []float64{1}}},
			}},
			want: Data{
				Messages: []types.MessageData{{Value: aws.String("hello")}},
				Results:  []types.MetricDataResult{{Id: aws.String("m1"), Values: []float64{1}}},
			},
		},
		{
			name: "a metric continues in the next page",
			pages: pages{
				"": {
					NextToken: aws.String("page2"),
					MetricDataResults: []types.MetricDataResult{{
						Id: aws.String("m1"), StatusCode: types.StatusCodePartialData,
						Timestamps: []time.Time{newest}, Values: []float64{2},
					}},
				},
				"page2": {
					MetricDataResults: []types.MetricDataResult{
						{
							Id: aws.String("m1"), StatusCode: types.StatusCodeComplete,
							Timestamps: []time.Time{oldest}, Values: []float64{1},
						},
						{Id: aws.String("m2"), StatusCode: types.StatusCodeComplete},
					},
				},
			},
			want: Data{Results: []types.MetricDataResult{
				{
					Id: aws.String("m1"), StatusCode: types.StatusCodeComplete,
					Timestamps: []time.Time{newest, oldest}, Values: []float64{2, 1},
				},
				{Id: aws.String("m2"), StatusCode: types.StatusCodeComplete},
			}},
		},
		{
			name:    "error in the second page",
			pages:   pages{"": {NextToken: aws.String("missing")}},
			wantErr: errAPI,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			api := mockGetMetricDataAPI(func(_ context.Context, params *cloudwatch.GetMetricDataInput, _ ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
				page, ok := tc.pages[aws.ToString(params.NextToken)]
				if !ok {
					return nil, errAPI
				}
				return page, nil
			})

			got, err := Fetch(t.Context(), api, &cloudwatch.GetMetricDataInput{})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got error %v, want %v", err, tc.wantErr)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("\n got: %+v\nwant: %+v", got, tc.want)
			}
		})
	}
}
