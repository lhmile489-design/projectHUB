import { describe, expect, test } from "vitest";

import errorCodes from "../../contract/error-codes.json";
import enums from "../../contract/enums.json";
import {
  API_ENUMS,
  API_ERROR_CODES,
  isApiErrorEnvelope,
  isBootstrap,
  isDirectoryResponse,
  isGroup,
  isGroupListResponse,
  isHealthResponse,
  isLog,
  isLoginResponse,
  isProjectDetail,
  isProjectListResponse,
  isProjectMembersResponse,
  isProjectSearchResponse,
  isOverviewResponse,
  isTask,
  isMember,
  isMemberListResponse,
  isSetupResponse,
  isTrashListResponse,
} from "./types";

interface Fixture {
  name: string;
  response: {
    status: number;
    body: unknown;
  };
}

const fixtureModules = import.meta.glob("../../contract/fixtures/*.json", {
  eager: true,
  import: "default",
}) as Record<string, Fixture>;
const fixtures = Object.values(fixtureModules);

const validators: Record<string, (value: unknown) => boolean> = {
  "health-ok": isHealthResponse,
  "unknown-api-404": isApiErrorEnvelope,
  "origin-rejected-403": isApiErrorEnvelope,
  "setup-201": isSetupResponse,
  "setup-replay-200": isSetupResponse,
  "setup-409": isApiErrorEnvelope,
  "bootstrap-uninitialized": isBootstrap,
  "bootstrap-guest": isBootstrap,
  "bootstrap-admin": isBootstrap,
  "login-200": isLoginResponse,
  "login-failed-401": isApiErrorEnvelope,
  "login-locked-403": isApiErrorEnvelope,
  "login-disabled-403": isApiErrorEnvelope,
  "session-invalid-401": isApiErrorEnvelope,
  "logout-204": (value) => value === null,
  "me-display-200": isLoginResponse,
  "me-display-409": isApiErrorEnvelope,
  "me-password-400": isApiErrorEnvelope,
  "me-password-204": (value) => value === null,
  "users-list-200": isMemberListResponse,
  "user-create-201": isMember,
  "user-create-409": isApiErrorEnvelope,
  "user-update-200": isMember,
  "user-update-409": isApiErrorEnvelope,
  "user-disable-200": isMember,
  "user-reset-204": (value) => value === null,
  "directory-200": isDirectoryResponse,
  "groups-list-200": isGroupListResponse,
  "group-create-201": isGroup,
  "group-create-409": isApiErrorEnvelope,
  "group-rename-200": isGroup,
  "group-rename-409": isApiErrorEnvelope,
  "group-order-200": isGroupListResponse,
  "group-delete-204": (value) => value === null,
  "group-delete-409": isApiErrorEnvelope,
  "projects-list-200": isProjectListResponse,
  "projects-list-m4-sample-200": isProjectListResponse,
  "overview-200": isOverviewResponse,
  "projects-search-200": isProjectSearchResponse,
  "projects-search-400": isApiErrorEnvelope,
  "project-detail-200": isProjectDetail,
  "project-update-200": isProjectDetail,
  "project-create-409": isApiErrorEnvelope,
  "project-members-200": isProjectMembersResponse,
  "project-trash-204": (value) => value === null,
  "trash-list-200": isTrashListResponse,
  "trash-list-empty-200": isTrashListResponse,
  "trash-purge-204": (value) => value === null,
  "trash-restore-409": isApiErrorEnvelope,
  "task-create-201": isTask,
  "log-create-201": isLog,
};

describe("contract fixtures", () => {
  test("fixtures are present", () => {
    expect(fixtures.length).toBeGreaterThan(0);
  });

  for (const fixture of fixtures) {
    test(fixture.name, () => {
      const validator = validators[fixture.name];
      if (!validator) {
        throw new Error(`No runtime validator for fixture "${fixture.name}"`);
      }
      expect(validator(fixture.response.body)).toBe(true);
    });
  }
});

describe("contract drift", () => {
  test("error codes match contract/error-codes.json", () => {
    expect([...API_ERROR_CODES].sort()).toEqual([...errorCodes.errorCodes].sort());
  });

  test("enums match contract/enums.json", () => {
    expect(Object.keys(API_ENUMS).sort()).toEqual(Object.keys(enums).sort());
    for (const [key, values] of Object.entries(enums)) {
      const actual = API_ENUMS[key as keyof typeof API_ENUMS];
      expect(actual).toBeDefined();
      expect([...actual].sort()).toEqual([...values].sort());
    }
  });
});
