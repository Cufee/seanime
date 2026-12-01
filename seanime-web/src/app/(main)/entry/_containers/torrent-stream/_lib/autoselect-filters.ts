import { Anime_AutoSelectMediaFilter, Anime_AutoSelectPreference } from "@/api/generated/types"

export const AUTOSELECT_DUB_LANGUAGE_OPTIONS = [
    { value: "en", label: "English" },
    { value: "ja", label: "Japanese" },
    { value: "fr", label: "French" },
    { value: "es", label: "Spanish" },
    { value: "de", label: "German" },
    { value: "it", label: "Italian" },
    { value: "pt", label: "Portuguese" },
    { value: "ru", label: "Russian" },
    { value: "zh", label: "Chinese" },
    { value: "ko", label: "Korean" },
] as const

export const AUTOSELECT_INHERIT_VALUE = "__inherit__"
export const AUTOSELECT_DUB_ANY_VALUE = "any"

export type MediaFilterDraft = {
    dubLanguage: string
    multipleAudioPreference: string
    multipleSubsPreference: string
    batchPreference: string
    bestReleasePreference: string
    providers: string[]
    resolutionsText: string
    releaseGroupsText: string
    includeTermsText: string
    excludeTermsText: string
    minSeedersText: string
    minSize: string
    maxSize: string
}

export function getDubLanguageLabel(code: string | undefined): string {
    if (!code) return ""
    if (code === AUTOSELECT_DUB_ANY_VALUE) return "Any audio"
    const found = AUTOSELECT_DUB_LANGUAGE_OPTIONS.find(opt => opt.value === code.toLowerCase())
    return found ? found.label : code
}

export function parseCommaList(text: string): string[] {
    return text
        .split(",")
        .map(item => item.trim())
        .filter(Boolean)
}

export function parseLineList(text: string): string[] {
    return text
        .split(/\r?\n/)
        .map(item => item.trim())
        .filter(Boolean)
}

export function mediaFilterToDraft(filter?: Anime_AutoSelectMediaFilter): MediaFilterDraft {
    return {
        dubLanguage: filter?.dubLanguage || AUTOSELECT_INHERIT_VALUE,
        multipleAudioPreference: filter?.multipleAudioPreference || AUTOSELECT_INHERIT_VALUE,
        multipleSubsPreference: filter?.multipleSubsPreference || AUTOSELECT_INHERIT_VALUE,
        batchPreference: filter?.batchPreference || AUTOSELECT_INHERIT_VALUE,
        bestReleasePreference: filter?.bestReleasePreference || AUTOSELECT_INHERIT_VALUE,
        providers: filter?.providers ?? [],
        resolutionsText: filter?.resolutions?.join(", ") ?? "",
        releaseGroupsText: filter?.releaseGroups?.join(", ") ?? "",
        includeTermsText: filter?.includeTerms?.join("\n") ?? "",
        excludeTermsText: filter?.excludeTerms?.join(", ") ?? "",
        minSeedersText: filter?.minSeeders !== undefined ? String(filter.minSeeders) : "",
        minSize: filter?.minSize ?? "",
        maxSize: filter?.maxSize ?? "",
    }
}

export function buildMediaFilterPayload(
    mediaId: number,
    dbId: number | undefined,
    draft: MediaFilterDraft,
): Anime_AutoSelectMediaFilter {
    const parsedSeeders = draft.minSeedersText.trim() !== ""
        ? Math.max(0, Number.parseInt(draft.minSeedersText.trim(), 10))
        : undefined

    const payload: Anime_AutoSelectMediaFilter = {
        dbId: dbId || 0,
        mediaId,
        dubLanguage: draft.dubLanguage === AUTOSELECT_INHERIT_VALUE ? undefined : draft.dubLanguage,
        multipleAudioPreference: draft.multipleAudioPreference === AUTOSELECT_INHERIT_VALUE
            ? undefined
            : draft.multipleAudioPreference as Anime_AutoSelectPreference,
        multipleSubsPreference: draft.multipleSubsPreference === AUTOSELECT_INHERIT_VALUE
            ? undefined
            : draft.multipleSubsPreference as Anime_AutoSelectPreference,
        batchPreference: draft.batchPreference === AUTOSELECT_INHERIT_VALUE
            ? undefined
            : draft.batchPreference as Anime_AutoSelectPreference,
        bestReleasePreference: draft.bestReleasePreference === AUTOSELECT_INHERIT_VALUE
            ? undefined
            : draft.bestReleasePreference as Anime_AutoSelectPreference,
        providers: draft.providers.filter(Boolean),
        resolutions: parseCommaList(draft.resolutionsText),
        releaseGroups: parseCommaList(draft.releaseGroupsText),
        includeTerms: parseLineList(draft.includeTermsText),
        excludeTerms: parseCommaList(draft.excludeTermsText),
        minSeeders: parsedSeeders !== undefined && !Number.isNaN(parsedSeeders) ? parsedSeeders : undefined,
        minSize: draft.minSize.trim() || undefined,
        maxSize: draft.maxSize.trim() || undefined,
    }

    return payload
}

export function hasActiveMediaFilter(filter?: Anime_AutoSelectMediaFilter): boolean {
    if (!filter) return false
    return Boolean(
        filter.dubLanguage ||
        filter.multipleAudioPreference ||
        filter.multipleSubsPreference ||
        filter.batchPreference ||
        filter.bestReleasePreference ||
        filter.providers?.length ||
        filter.releaseGroups?.length ||
        filter.resolutions?.length ||
        filter.includeTerms?.length ||
        filter.excludeTerms?.length ||
        filter.minSeeders !== undefined ||
        filter.minSize ||
        filter.maxSize,
    )
}

export function formatMediaFilterSummary(filter?: Anime_AutoSelectMediaFilter): string[] {
    if (!filter) return []
    const items: string[] = []

    if (filter.dubLanguage) {
        if (filter.dubLanguage === AUTOSELECT_DUB_ANY_VALUE) {
            items.push("Any audio")
        } else if (filter.dubLanguage === "ja") {
            items.push("Japanese audio")
        } else {
            items.push(`${getDubLanguageLabel(filter.dubLanguage)} dub`)
        }
    }

    if (filter.multipleAudioPreference) {
        const labelMap: Record<Anime_AutoSelectPreference, string> = {
            neutral: "Multi-Audio: Neutral",
            prefer: "Prefer Multi-Audio",
            only: "Multi-Audio only",
            avoid: "Avoid Multi-Audio",
            never: "No Multi-Audio",
        }
        items.push(labelMap[filter.multipleAudioPreference])
    }

    if (filter.resolutions?.length) {
        items.push(filter.resolutions.join("/"))
    }

    if (filter.releaseGroups?.length) {
        items.push(filter.releaseGroups.slice(0, 2).join(", "))
    }

    if (filter.includeTerms?.length) {
        items.push(`+${filter.includeTerms.length} required`)
    }

    if (filter.excludeTerms?.length) {
        items.push(`-${filter.excludeTerms.length} excluded`)
    }

    if (filter.batchPreference) {
        items.push(`Batches: ${filter.batchPreference}`)
    }

    if (filter.multipleSubsPreference) {
        items.push(`Multi-Subs: ${filter.multipleSubsPreference}`)
    }

    if (filter.bestReleasePreference) {
        items.push(`Best: ${filter.bestReleasePreference}`)
    }

    if (filter.providers?.length) {
        items.push(`${filter.providers.length} provider${filter.providers.length > 1 ? "s" : ""}`)
    }

    if (filter.minSeeders !== undefined) {
        items.push(`>=${filter.minSeeders} seeders`)
    }

    if (filter.minSize || filter.maxSize) {
        items.push(`${filter.minSize || "0"}-${filter.maxSize || "∞"}`)
    }

    return items
}
