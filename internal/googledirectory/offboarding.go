// Package googledirectory applies account disablements reported by Google.
package googledirectory

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	directory "google.golang.org/api/admin/directory/v1"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/impersonate"
	"google.golang.org/api/option"
)

var customerID = regexp.MustCompile(`^C[0-9A-Za-z]+$`)

func ValidCustomer(id string) bool { return customerID.MatchString(id) }

func NewReader(ctx context.Context, reader string) (*directory.Service, error) {
	token, err := impersonate.CredentialsTokenSource(ctx, impersonate.CredentialsConfig{
		TargetPrincipal: reader, Scopes: []string{directory.AdminDirectoryUserReadonlyScope}, Lifetime: 10 * time.Minute,
	})
	if err != nil {
		return nil, errors.New("directory sync: workload identity unavailable")
	}
	svc, err := directory.NewService(ctx, option.WithTokenSource(token))
	if err != nil {
		return nil, errors.New("directory sync: read-only workload credentials unavailable")
	}
	return svc, nil
}

// DisableSignIn disables an existing Google sign-in for the configured tenant.
type DisableSignIn func(ctx context.Context, subject string) error

// Google lists deleted users separately. Absence from either inventory is
// insufficient to disable a person. Only a positive status affects a binding.
func Reconcile(ctx context.Context, svc *directory.Service, disable DisableSignIn, customer string) error {
	if disable == nil || !ValidCustomer(customer) {
		return errors.New("directory sync: explicit tenant and customer ID required")
	}
	for _, deleted := range []string{"false", "true"} {
		list := svc.Users.List().Customer(customer).ShowDeleted(deleted).MaxResults(500).
			Fields("nextPageToken,users(id,customerId,suspended,archived,deletionTime)")
		err := list.Pages(ctx, func(page *directory.Users) error {
			for _, u := range page.Users {
				if u == nil || u.Id == "" || (u.CustomerId != customer && (deleted != "true" || u.CustomerId != "")) {
					return errors.New("unexpected account in Google Directory response")
				}
				if deleted == "true" {
					if _, err := time.Parse(time.RFC3339, u.DeletionTime); err != nil {
						return errors.New("directory sync: deleted account lacks a deletion timestamp")
					}
				} else if !u.Suspended && !u.Archived {
					continue
				}
				if err := disable(ctx, u.Id); err != nil {
					return errors.New("could not persist Google account disablement")
				}
			}
			return nil
		})
		if err != nil {
			// API errors can include personal data in their response body.
			var apiErr *googleapi.Error
			if errors.As(err, &apiErr) {
				return fmt.Errorf("directory sync: Google returned HTTP %d", apiErr.Code)
			}
			return errors.New("directory sync: reconciliation incomplete")
		}
	}
	return nil
}
