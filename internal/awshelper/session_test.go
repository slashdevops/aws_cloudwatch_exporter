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
package awshelper

// https://aws.amazon.com/blogs/developer/mocking-out-then-aws-sdk-for-go-for-unit-testing/

import (
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
)

const (
	exampleAccessKeyID     = "AKIAIOSFODNN7EXAMPLE"
	exampleSecretAccessKey = "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
)

// unsetAWSEnv removes every AWS_* variable for the duration of the test, so the
// result depends neither on the developer's environment nor on other tests.
func unsetAWSEnv(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		key, value, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(key, "AWS_") {
			continue
		}
		t.Setenv(key, value) // restores the original value when the test ends
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNewSession(t *testing.T) {
	// Every case sets AWS_SHARED_CREDENTIALS_FILE and AWS_CONFIG_FILE, otherwise
	// the SDK reads the developer's own files in ~/.aws
	testCases := []struct {
		name       string
		envVars    map[string]string
		want       credentials.Value
		wantRegion string
	}{
		{
			name: "EnvVars",
			envVars: map[string]string{
				"AWS_SHARED_CREDENTIALS_FILE": "testdata/nothing",
				"AWS_CONFIG_FILE":             "testdata/nothing",
				"AWS_ACCESS_KEY_ID":           exampleAccessKeyID,
				"AWS_SECRET_ACCESS_KEY":       exampleSecretAccessKey,
				"AWS_SESSION_TOKEN":           "TheToken",
				"AWS_REGION":                  "eu-west-1",
			},
			want: credentials.Value{
				AccessKeyID:     exampleAccessKeyID,
				SecretAccessKey: exampleSecretAccessKey,
				SessionToken:    "TheToken",
				ProviderName:    "EnvConfigCredentials",
			},
			wantRegion: "eu-west-1",
		},
		{
			name: "FilesDefaultProfile",
			envVars: map[string]string{
				"AWS_SHARED_CREDENTIALS_FILE": "testdata/default/credentials",
				"AWS_CONFIG_FILE":             "testdata/default/config",
			},
			want: credentials.Value{
				AccessKeyID:     exampleAccessKeyID,
				SecretAccessKey: exampleSecretAccessKey,
				SessionToken:    "DefaultToken",
				ProviderName:    "SharedConfigCredentials: testdata/default/credentials",
			},
			wantRegion: "eu-west-1",
		},
		{
			name: "FilesNamedProfile",
			envVars: map[string]string{
				"AWS_SHARED_CREDENTIALS_FILE": "testdata/case1/credentials",
				"AWS_CONFIG_FILE":             "testdata/case1/config",
				"AWS_PROFILE":                 "case1",
			},
			want: credentials.Value{
				AccessKeyID:     exampleAccessKeyID,
				SecretAccessKey: exampleSecretAccessKey,
				ProviderName:    "SharedConfigCredentials: testdata/case1/credentials",
			},
			wantRegion: "us-west-1",
		},
		{
			name: "EnvVarsOverrideFiles",
			envVars: map[string]string{
				"AWS_SHARED_CREDENTIALS_FILE": "testdata/default/credentials",
				"AWS_CONFIG_FILE":             "testdata/default/config",
				"AWS_ACCESS_KEY_ID":           exampleAccessKeyID,
				"AWS_SECRET_ACCESS_KEY":       exampleSecretAccessKey,
				"AWS_SESSION_TOKEN":           "EnvToken",
			},
			want: credentials.Value{
				AccessKeyID:     exampleAccessKeyID,
				SecretAccessKey: exampleSecretAccessKey,
				SessionToken:    "EnvToken",
				ProviderName:    "EnvConfigCredentials",
			},
			wantRegion: "eu-west-1",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			unsetAWSEnv(t)
			for key, value := range tc.envVars {
				t.Setenv(key, value)
			}

			s := NewSession()

			got, err := s.Config.Credentials.Get()
			if err != nil {
				t.Fatalf("getting the session credentials: %s", err)
			}
			if got != tc.want {
				t.Errorf("credentials:\n got: %+v\nwant: %+v", got, tc.want)
			}
			if region := aws.StringValue(s.Config.Region); region != tc.wantRegion {
				t.Errorf("region: got %q, want %q", region, tc.wantRegion)
			}
		})
	}
}
