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

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

// LoadConfig returns the AWS configuration from the default chain of the SDK:
// environment variables, shared files, web identity, container and instance roles.
// https://docs.aws.amazon.com/sdk-for-go/v2/developer-guide/configure-gosdk.html
//
// AWS_ROLE_ARN is a role to assume with those credentials.
func LoadConfig(ctx context.Context, logger *slog.Logger) (aws.Config, error) {
	opts := []func(*config.LoadOptions) error{
		// in case of assume role with MFA
		config.WithAssumeRoleCredentialOptions(func(o *stscreds.AssumeRoleOptions) {
			o.TokenProvider = stscreds.StdinTokenProvider
		}),
	}

	// Selecting the profile explicitly gives it preference over the credentials
	// in the environment variables.
	if profile := os.Getenv("AWS_PROFILE"); profile != "" {
		logger.Debug("using AWS profile", "profile", profile)
		opts = append(opts, config.WithSharedConfigProfile(profile))
	}

	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return aws.Config{}, fmt.Errorf("loading AWS configuration: %w", err)
	}

	// With a web identity (e.g.: EKS service accounts) AWS_ROLE_ARN belongs to
	// it and the SDK has already used it.
	roleARN := os.Getenv("AWS_ROLE_ARN")
	if roleARN != "" && os.Getenv("AWS_WEB_IDENTITY_TOKEN_FILE") == "" {
		logger.Debug("assuming AWS role", "role", roleARN)
		provider := stscreds.NewAssumeRoleProvider(sts.NewFromConfig(cfg), roleARN)
		cfg.Credentials = aws.NewCredentialsCache(provider)
	}

	return cfg, nil
}
