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

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"
)

// GetMetricDataAPI is the only operation of the CloudWatch client this exporter uses.
// https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/unit-testing.html
type GetMetricDataAPI interface {
	GetMetricData(ctx context.Context, params *cloudwatch.GetMetricDataInput, optFns ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error)
}

// Data is the content of all the pages of a GetMetricData request.
type Data struct {
	Messages []types.MessageData
	Results  []types.MetricDataResult
}

// Fetch requests every page of the metrics defined in input.
func Fetch(ctx context.Context, api GetMetricDataAPI, input *cloudwatch.GetMetricDataInput) (Data, error) {
	var data Data
	position := make(map[string]int) // of each metric id in data.Results

	pages := cloudwatch.NewGetMetricDataPaginator(api, input)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return Data{}, err
		}
		data.Messages = append(data.Messages, page.Messages...)

		for _, r := range page.MetricDataResults {
			id := aws.ToString(r.Id)
			i, ok := position[id]
			if !ok {
				position[id] = len(data.Results)
				data.Results = append(data.Results, r)
				continue
			}

			// The values of one metric may continue in the next page
			known := &data.Results[i]
			known.StatusCode = r.StatusCode
			known.Messages = append(known.Messages, r.Messages...)
			known.Timestamps = append(known.Timestamps, r.Timestamps...)
			known.Values = append(known.Values, r.Values...)
		}
	}

	return data, nil
}
