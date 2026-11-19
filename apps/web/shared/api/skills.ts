import { authedFetch, authedRequest } from "@/shared/api/authed-client";
import { pathParam } from "@/shared/api/http-client";
import type { PagePayload } from "@/shared/api/common-types";
import type {
  PatchSkillRequest,
  SkillDTO,
  SkillData,
  SkillDeleteData,
  SkillPage,
  SkillSummaryDTO,
  SkillSummaryPage,
  WriteSkillRequest,
} from "@/shared/api/skills-types";

export type SkillImportStart = {
  token: string;
  expiresAt: string;
  paths: string[];
  refs?: string[];
  githubSha?: string;
  source?: string;
};

export type SkillImportPreview = {
  token: string;
  expiresAt: string;
  githubSha?: string;
  source?: string;
  path: string;
  skill: SkillDTO;
  files: Array<{ path: string; sizeBytes: number }>;
  warnings?: string[];
};

export type SkillFile = { path: string; sizeBytes: number };

export async function startMySkillImportFromZip(accessToken: string, file: File): Promise<SkillImportStart> {
  const body = new FormData();
  body.append("file", file);
  return authedRequest<SkillImportStart>("/api/v1/skills/mine/imports", { method: "POST", accessToken, body }, true);
}

export async function previewMySkillImport(accessToken: string, token: string, path: string): Promise<SkillImportPreview> {
  return authedRequest<SkillImportPreview>("/api/v1/skills/mine/imports/preview", { method: "POST", accessToken, body: { token, path } }, true);
}

export async function confirmMySkillImport(accessToken: string, token: string): Promise<SkillData> {
  return authedRequest<SkillData>("/api/v1/skills/mine/imports/confirm", { method: "POST", accessToken, body: { token } }, true);
}

export async function listMySkillFiles(accessToken: string, id: number): Promise<SkillFile[]> {
  const result = await authedRequest<{ files: SkillFile[] }>(`/api/v1/skills/mine/${pathParam(id)}/files`, { accessToken }, true);
  return result.files ?? [];
}

export async function downloadMySkillFile(accessToken: string, id: number, path: string): Promise<Blob> {
  const query = new URLSearchParams({ path });
  const response = await authedFetch(`/api/v1/skills/mine/${pathParam(id)}/files/download?${query}`, { accessToken, method: "GET" }, true);
  return response.blob();
}

type SkillListOptions = {
  ids?: number[];
  query?: string;
  enabled?: boolean;
  page?: number;
  pageSize?: number;
};

function skillListPath(basePath: string, options: SkillListOptions = {}): string {
  const params = new URLSearchParams({
    page: String(options.page ?? 1),
    page_size: String(options.pageSize ?? 50),
  });
  if (options.query?.trim()) params.set("q", options.query.trim());
  for (const id of options.ids ?? []) {
    if (Number.isInteger(id) && id > 0) params.append("id", String(id));
  }
  if (typeof options.enabled === "boolean") params.set("enabled", String(options.enabled));
  return `${basePath}?${params.toString()}`;
}

function normalizePagePayload(data: PagePayload<SkillDTO>): SkillPage {
  return {
    results: data.results ?? [],
    total: data.total ?? 0,
  };
}

function normalizeSummaryPagePayload(data: PagePayload<SkillSummaryDTO>): SkillSummaryPage {
  return {
    results: data.results ?? [],
    total: data.total ?? 0,
  };
}

export async function listVisibleSkills(
  accessToken: string,
  options: SkillListOptions = {},
  signal?: AbortSignal,
): Promise<SkillSummaryPage> {
  const data = await authedRequest<PagePayload<SkillSummaryDTO>>(
    skillListPath("/api/v1/skills", options),
    { accessToken, signal },
    true,
  );
  return normalizeSummaryPagePayload(data);
}

export async function getVisibleSkill(accessToken: string, id: number): Promise<SkillData> {
  return authedRequest<SkillData>(`/api/v1/skills/${pathParam(id)}`, { accessToken }, true);
}

export async function listMySkills(accessToken: string, options: SkillListOptions = {}): Promise<SkillPage> {
  const data = await authedRequest<PagePayload<SkillDTO>>(
    skillListPath("/api/v1/skills/mine", options),
    { accessToken },
    true,
  );
  return normalizePagePayload(data);
}

export async function createMySkill(accessToken: string, payload: WriteSkillRequest): Promise<SkillData> {
  return authedRequest<SkillData>("/api/v1/skills/mine", { method: "POST", accessToken, body: payload }, true);
}

export async function updateMySkill(
  accessToken: string,
  id: number,
  payload: PatchSkillRequest,
): Promise<SkillData> {
  return authedRequest<SkillData>(
    `/api/v1/skills/mine/${pathParam(id)}`,
    { method: "PATCH", accessToken, body: payload },
    true,
  );
}

export async function deleteMySkill(accessToken: string, id: number): Promise<SkillDeleteData> {
  return authedRequest<SkillDeleteData>(
    `/api/v1/skills/mine/${pathParam(id)}`,
    { method: "DELETE", accessToken },
    true,
  );
}

export async function listAdminSkills(
  accessToken: string,
  options: SkillListOptions = {},
  signal?: AbortSignal,
): Promise<SkillPage> {
  const data = await authedRequest<PagePayload<SkillDTO>>(
    skillListPath("/api/v1/admin/skills", options),
    { accessToken, signal },
    true,
  );
  return normalizePagePayload(data);
}

export async function createAdminSkill(accessToken: string, payload: WriteSkillRequest): Promise<SkillData> {
  return authedRequest<SkillData>("/api/v1/admin/skills", { method: "POST", accessToken, body: payload }, true);
}

export async function startAdminSkillImportFromZip(accessToken: string, file: File): Promise<SkillImportStart> {
  const body = new FormData();
  body.append("file", file);
  return authedRequest<SkillImportStart>("/api/v1/admin/skills/imports", { method: "POST", accessToken, body }, true);
}

export async function previewAdminSkillImport(accessToken: string, token: string, path: string): Promise<SkillImportPreview> {
  return authedRequest<SkillImportPreview>("/api/v1/admin/skills/imports/preview", { method: "POST", accessToken, body: { token, path } }, true);
}

export async function confirmAdminSkillImport(accessToken: string, token: string): Promise<SkillData> {
  return authedRequest<SkillData>("/api/v1/admin/skills/imports/confirm", { method: "POST", accessToken, body: { token } }, true);
}

export async function listAdminSkillFiles(accessToken: string, id: number): Promise<SkillFile[]> {
  const result = await authedRequest<{ files: SkillFile[] }>(`/api/v1/admin/skills/${pathParam(id)}/files`, { accessToken }, true);
  return result.files ?? [];
}

export async function updateAdminSkill(
  accessToken: string,
  id: number,
  payload: PatchSkillRequest,
): Promise<SkillData> {
  return authedRequest<SkillData>(
    `/api/v1/admin/skills/${pathParam(id)}`,
    { method: "PATCH", accessToken, body: payload },
    true,
  );
}

export async function deleteAdminSkill(accessToken: string, id: number): Promise<SkillDeleteData> {
  return authedRequest<SkillDeleteData>(
    `/api/v1/admin/skills/${pathParam(id)}`,
    { method: "DELETE", accessToken },
    true,
  );
}
