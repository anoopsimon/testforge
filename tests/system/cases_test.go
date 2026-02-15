//go:build system

package system_test

import "path/filepath"

type specCase struct {
	Name              string
	File              string
	OperationID       string
	Method            string
	Path              string
	XMLOnlyOpID       string
	OverridePath      string
	OverrideField     string
	OverrideValue     string
	MeaningfulProfile string
	ExpectedCount     int
	Seed              int64
}

func systemSpecCases() []specCase {
	return []specCase{
		{
			Name:              "openapi-3.0",
			File:              filepath.Join("samples", "customer-api.yaml"),
			OperationID:       "createCustomer",
			Method:            "POST",
			Path:              "/v1/customers",
			XMLOnlyOpID:       "createXml",
			OverridePath:      "$.userId",
			OverrideField:     "userId",
			OverrideValue:     "system-user-30",
			MeaningfulProfile: "customer",
			ExpectedCount:     5,
			Seed:              12345,
		},
		{
			Name:              "openapi-3.1",
			File:              filepath.Join("samples", "customer-api-3.1.yaml"),
			OperationID:       "createCustomer",
			Method:            "POST",
			Path:              "/v1/customers",
			XMLOnlyOpID:       "createXml",
			OverridePath:      "$.userId",
			OverrideField:     "userId",
			OverrideValue:     "system-user-31",
			MeaningfulProfile: "customer",
			ExpectedCount:     5,
			Seed:              22345,
		},
		{
			Name:              "swagger-2.0",
			File:              filepath.Join("samples", "customer-api-swagger2.yaml"),
			OperationID:       "createCustomer",
			Method:            "POST",
			Path:              "/v1/customers",
			XMLOnlyOpID:       "createXml",
			OverridePath:      "$.userId",
			OverrideField:     "userId",
			OverrideValue:     "system-user-20",
			MeaningfulProfile: "customer",
			ExpectedCount:     5,
			Seed:              32345,
		},
		{
			Name:              "swagger-2.0-petstore-json",
			File:              filepath.Join("samples", "petstore-swagger-v2.json"),
			OperationID:       "addPet",
			Method:            "POST",
			Path:              "/pet",
			XMLOnlyOpID:       "uploadFile",
			OverridePath:      "$.name",
			OverrideField:     "name",
			OverrideValue:     "system-pet-name",
			MeaningfulProfile: "petstore",
			ExpectedCount:     3,
			Seed:              98765,
		},
	}
}

func directiveSpecCases() []specCase {
	out := make([]specCase, 0)
	for _, tc := range systemSpecCases() {
		if tc.MeaningfulProfile == "customer" {
			out = append(out, tc)
		}
	}
	return out
}
