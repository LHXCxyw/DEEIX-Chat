import { useTranslations } from "next-intl";
import * as React from "react";
import { toast } from "sonner";

import { orderSkills, type SkillListItem, skillKey } from "@/features/library/model/library-skill-list";
import { useLocalizedErrorMessage } from "@/i18n/use-localized-error";
import {
  confirmMySkillImport,
  createMySkill,
  deleteMySkill,
  downloadMySkillFile,
  getVisibleSkill,
  listMySkillFiles,
  listMySkills,
  listVisibleSkills,
  previewMySkillImport,
  startMySkillImportFromZip,
  updateMySkill,
  type SkillFile,
} from "@/shared/api/skills";
import type { SkillDTO } from "@/shared/api/skills-types";
import { resolveAccessToken } from "@/shared/auth/resolve-access-token";
import { skillFormIsWithinLimits, skillPayloadFromForm, skillPayloadIsComplete, type SkillFormValue } from "@/entities/skill";

const SKILL_PAGE_SIZE = 100;

/**
 * The user's own skills plus the built-in ones, with create/update/delete and
 * an optimistic enabled toggle that rolls back on failure.
 */
export function useLibrarySkillList() {
  const t = useTranslations("library");
  const resolveErrorMessage = useLocalizedErrorMessage();
  const [items, setItems] = React.useState<SkillListItem[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [saving, setSaving] = React.useState(false);
  const [skillFiles, setSkillFiles] = React.useState<{ id: number; files: SkillFile[] } | null>(null);
  const filesRequest = React.useRef(0);

  const reload = React.useCallback(async () => {
    setLoading(true);
    try {
      const token = await resolveAccessToken();
      if (!token) {
        setItems([]);
        return;
      }
      const [mine, visible] = await Promise.all([
        listMySkills(token, { page: 1, pageSize: SKILL_PAGE_SIZE }),
        listVisibleSkills(token, { page: 1, pageSize: SKILL_PAGE_SIZE }),
      ]);
      setItems(orderSkills([...mine.results, ...visible.results.filter((item) => item.scope === "builtin")]));
    } catch (error) {
      toast.error(t("skillsLoadFailed"), { description: resolveErrorMessage(error) });
    } finally {
      setLoading(false);
    }
  }, [resolveErrorMessage, t]);

  React.useEffect(() => {
    void reload();
  }, [reload]);

  /** Loads the full markdown of a read-only (built-in) skill; resolves null when unavailable. */
  const loadVisibleSkill = React.useCallback(async (id: number): Promise<SkillDTO | null> => {
    try {
      const token = await resolveAccessToken();
      if (!token) return null;
      const data = await getVisibleSkill(token, id);
      return data.skill;
    } catch (error) {
      toast.error(t("skillsLoadFailed"), { description: resolveErrorMessage(error) });
      return null;
    }
  }, [resolveErrorMessage, t]);

  // `onSaved` runs inside the request flow (before `saving` resets) so the
  // dialog closes in the same update as before the extraction.
  const saveSkill = React.useCallback(async (form: SkillFormValue, onSaved: () => void) => {
    const payload = skillPayloadFromForm(form);
    if (!skillPayloadIsComplete(payload)) {
      toast.error(t("skillInvalid"));
      return;
    }
    if (!skillFormIsWithinLimits(form)) {
      toast.error(t("skillTooLong"));
      return;
    }
    setSaving(true);
    try {
      const token = await resolveAccessToken();
      if (!token) return;
      if (form.id) {
        const data = await updateMySkill(token, form.id, payload);
        setItems((current) => orderSkills(current.map((item) => (skillKey(item) === skillKey(data.skill) ? data.skill : item))));
        toast.success(t("skillUpdated"));
      } else {
        const data = await createMySkill(token, payload);
        setItems((current) => orderSkills([...current, data.skill]));
        toast.success(t("skillCreated"));
      }
      onSaved();
    } catch (error) {
      toast.error(form.id ? t("skillUpdateFailed") : t("skillCreateFailed"), { description: resolveErrorMessage(error) });
    } finally {
      setSaving(false);
    }
  }, [resolveErrorMessage, t]);

  const deleteSkill = React.useCallback(async (target: SkillDTO) => {
    try {
      const token = await resolveAccessToken();
      if (!token) return;
      await deleteMySkill(token, target.id);
      setItems((current) => current.filter((item) => skillKey(item) !== skillKey(target)));
      toast.success(t("skillDeleted"));
    } catch (error) {
      toast.error(t("skillDeleteFailed"), { description: resolveErrorMessage(error) });
    }
  }, [resolveErrorMessage, t]);

  const loadMySkillFiles = React.useCallback(async (id: number) => {
    const request = ++filesRequest.current;
    setSkillFiles(null);
    try {
      const token = await resolveAccessToken();
      if (!token) return;
      const files = await listMySkillFiles(token, id);
      if (request === filesRequest.current) setSkillFiles({ id, files });
    } catch (error) {
      if (request === filesRequest.current) {
        toast.error(t("skillsLoadFailed"), { description: resolveErrorMessage(error) });
      }
    }
  }, [resolveErrorMessage, t]);

  // GitHub 安装改为对话内由内置技能安装能力完成，这里只保留技能目录 ZIP 上传。
  const beginImport = React.useCallback(async (file: File | null) => {
    if (!file) return null;
    const token = await resolveAccessToken();
    if (!token) return null;
    try {
      return await startMySkillImportFromZip(token, file);
    } catch (error) {
      toast.error(t("skillImportFailed"), { description: resolveErrorMessage(error) });
      throw error;
    }
  }, [resolveErrorMessage, t]);

  const previewImport = React.useCallback(async (tokenValue: string, path: string) => {
    const token = await resolveAccessToken();
    if (!token) return null;
    try {
      return await previewMySkillImport(token, tokenValue, path);
    } catch (error) {
      toast.error(t("skillImportFailed"), { description: resolveErrorMessage(error) });
      throw error;
    }
  }, [resolveErrorMessage, t]);

  const confirmImport = React.useCallback(async (tokenValue: string) => {
    const token = await resolveAccessToken();
    if (!token) return null;
    try {
      const data = await confirmMySkillImport(token, tokenValue);
      setItems((current) => orderSkills([...current.filter((item) => item.id !== data.skill.id), data.skill]));
      toast.success(t("skillImported"));
      return data.skill;
    } catch (error) {
      toast.error(t("skillImportFailed"), { description: resolveErrorMessage(error) });
      throw error;
    }
  }, [resolveErrorMessage, t]);

  const downloadSkillFile = React.useCallback(async (id: number, file: SkillFile) => {
    const token = await resolveAccessToken();
    if (!token) return;
    try {
      const blob = await downloadMySkillFile(token, id, file.path);
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = file.path.split("/").pop() || "file";
      anchor.click();
      URL.revokeObjectURL(url);
    } catch (error) {
      toast.error(t("skillFileDownloadFailed"), { description: resolveErrorMessage(error) });
    }
  }, [resolveErrorMessage, t]);

  const toggleEnabled = React.useCallback(
    async (item: SkillDTO, enabled: boolean) => {
      if (item.scope !== "user") return;
      const previous = item;
      setItems((current) => orderSkills(current.map((row) => (skillKey(row) === skillKey(item) ? { ...row, enabled } : row))));
      try {
        const token = await resolveAccessToken();
        if (!token) return;
        const data = await updateMySkill(token, item.id, { enabled });
        setItems((current) => orderSkills(current.map((row) => (skillKey(row) === skillKey(data.skill) ? data.skill : row))));
      } catch (error) {
        setItems((current) => orderSkills(current.map((row) => (skillKey(row) === skillKey(previous) ? previous : row))));
        toast.error(t("skillUpdateFailed"), { description: resolveErrorMessage(error) });
      }
    },
    [resolveErrorMessage, t],
  );

  return { items, loading, saving, skillFiles, loadVisibleSkill, loadMySkillFiles, saveSkill, deleteSkill, toggleEnabled, beginImport, previewImport, confirmImport, downloadSkillFile };
}
