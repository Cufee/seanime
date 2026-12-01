import { Anime_AutoSelectMediaFilter, Anime_AutoSelectPreference, Anime_AutoSelectProfile } from "@/api/generated/types"
import { useAnimeListTorrentProviderExtensions } from "@/api/hooks/extensions.hooks"
import {
    useDeleteAutoSelectMediaFilter,
    useGetAutoSelectMediaFilter,
    useGetAutoSelectProfile,
    useSaveAutoSelectMediaFilter,
} from "@/api/hooks/torrent_search.hooks"
import {
    AUTOSELECT_DUB_ANY_VALUE,
    AUTOSELECT_DUB_LANGUAGE_OPTIONS,
    AUTOSELECT_INHERIT_VALUE,
    buildMediaFilterPayload,
    formatMediaFilterSummary,
    getDubLanguageLabel,
    hasActiveMediaFilter,
    MediaFilterDraft,
    mediaFilterToDraft,
    parseCommaList,
} from "@/app/(main)/entry/_containers/torrent-stream/_lib/autoselect-filters"
import { Button } from "@/components/ui/button"
import { Combobox } from "@/components/ui/combobox"
import { Modal } from "@/components/ui/modal"
import { Select } from "@/components/ui/select"
import { Separator } from "@/components/ui/separator"
import { TextInput } from "@/components/ui/text-input"
import { Textarea } from "@/components/ui/textarea"
import capitalize from "lodash/capitalize"
import React from "react"
import { BiChevronDown, BiChevronRight } from "react-icons/bi"
import { LuSlidersHorizontal } from "react-icons/lu"
import { toast } from "sonner"

type AnimeAutoSelectFilterButtonProps = {
    mediaId: number
}

export function AnimeAutoSelectFilterButton({ mediaId }: AnimeAutoSelectFilterButtonProps) {
    const [isOpen, setIsOpen] = React.useState(false)
    const { data: mediaFilter, isLoading } = useGetAutoSelectMediaFilter(mediaId)
    const { data: globalProfile } = useGetAutoSelectProfile()

    const active = hasActiveMediaFilter(mediaFilter)
    const summary = React.useMemo(() => formatMediaFilterSummary(mediaFilter), [mediaFilter])

    const buttonLabel = React.useMemo(() => {
        if (!active || summary.length === 0) return "Filters"
        const visible = summary.slice(0, 2).join(" · ")
        const extra = summary.length > 2 ? ` +${summary.length - 2}` : ""
        return `Filters: ${visible}${extra}`
    }, [active, summary])

    return (
        <>
            <Button
                data-anime-autoselect-filter-button
                intent={active ? "primary-subtle" : "gray-subtle"}
                size="sm"
                className="rounded-full"
                onClick={() => setIsOpen(true)}
                loading={isLoading}
                leftIcon={<LuSlidersHorizontal className="text-sm" />}
            >
                {buttonLabel}
            </Button>

            <Modal
                open={isOpen}
                onOpenChange={setIsOpen}
                title="Auto-select filters"
                contentClass="max-w-2xl"
            >
                <AnimeAutoSelectFilterForm
                    mediaId={mediaId}
                    mediaFilter={mediaFilter}
                    globalProfile={globalProfile}
                    onClose={() => setIsOpen(false)}
                />
            </Modal>
        </>
    )
}

type AnimeAutoSelectFilterFormProps = {
    mediaId: number
    mediaFilter?: Anime_AutoSelectMediaFilter
    globalProfile?: Anime_AutoSelectProfile
    onClose: () => void
}

function AnimeAutoSelectFilterForm(props: AnimeAutoSelectFilterFormProps) {
    const { mediaId, mediaFilter, globalProfile, onClose } = props

    const { mutate: saveFilter, isPending: saving } = useSaveAutoSelectMediaFilter(mediaId)
    const { mutate: deleteFilter, isPending: deleting } = useDeleteAutoSelectMediaFilter(mediaId)
    const { data: providerExtensions } = useAnimeListTorrentProviderExtensions()

    const [draft, setDraft] = React.useState<MediaFilterDraft>(() => mediaFilterToDraft(mediaFilter))

    const hasAdvancedOverrides = React.useCallback((f?: Anime_AutoSelectMediaFilter) => {
        if (!f) return false
        return Boolean(
            f.resolutions?.length ||
            f.releaseGroups?.length ||
            f.includeTerms?.length ||
            f.excludeTerms?.length ||
            f.providers?.length ||
            f.batchPreference ||
            f.multipleSubsPreference ||
            f.bestReleasePreference ||
            f.minSeeders !== undefined ||
            f.minSize ||
            f.maxSize,
        )
    }, [])

    const [showAdvanced, setShowAdvanced] = React.useState(() => hasAdvancedOverrides(mediaFilter))

    React.useEffect(() => {
        setDraft(mediaFilterToDraft(mediaFilter))
        if (hasAdvancedOverrides(mediaFilter)) {
            setShowAdvanced(true)
        }
    }, [mediaFilter, hasAdvancedOverrides])

    const hasGlobalDub = !!globalProfile?.dubLanguage
    const globalDubLabel = hasGlobalDub
        ? `Default (${getDubLanguageLabel(globalProfile?.dubLanguage)})`
        : "Default (Any)"

    const dubLanguageOptions = React.useMemo(() => [
        { label: globalDubLabel, value: AUTOSELECT_INHERIT_VALUE },
        ...(hasGlobalDub ? [{ label: "Any audio (disable global filter)", value: AUTOSELECT_DUB_ANY_VALUE }] : []),
        ...AUTOSELECT_DUB_LANGUAGE_OPTIONS.map(opt => ({ label: opt.label, value: opt.value })),
    ], [globalDubLabel, hasGlobalDub])

    const preferenceOptions = React.useCallback((globalPref?: Anime_AutoSelectPreference, without: string[] = []) => {
        const globalLabel = globalPref && globalPref !== "neutral"
            ? `Default (${capitalize(globalPref)})`
            : "Default (Neutral)"
        return [
            { label: globalLabel, value: AUTOSELECT_INHERIT_VALUE },
            { label: "Neutral", value: "neutral" },
            { label: "Prefer", value: "prefer" },
            { label: "Avoid", value: "avoid" },
            { label: "Only", value: "only" },
            { label: "Never", value: "never" },
        ].filter(opt => !without.includes(opt.value))
    }, [])

    const providerOptions = React.useMemo(() => {
        return (providerExtensions ?? []).map(ext => ({
            label: ext.name,
            textValue: ext.name,
            value: ext.id,
        }))
    }, [providerExtensions])

    const toggleCommaSuggestion = (field: "resolutionsText" | "releaseGroupsText", suggestion: string) => {
        setDraft(prev => {
            const current = parseCommaList(prev[field])
            const exists = current.some(item => item.toLowerCase() === suggestion.toLowerCase())
            const next = exists
                ? current.filter(item => item.toLowerCase() !== suggestion.toLowerCase())
                : [...current, suggestion]
            return {
                ...prev,
                [field]: next.join(", "),
            }
        })
    }

    const handleSubmit = (e: React.FormEvent) => {
        e.preventDefault()
        const payload = buildMediaFilterPayload(mediaId, mediaFilter?.dbId, draft)
        saveFilter({ filter: payload }, {
            onSuccess: () => {
                toast.success("Auto-select filters saved")
                onClose()
            },
        })
    }

    const handleReset = () => {
        deleteFilter(undefined, {
            onSuccess: () => {
                toast.success("Auto-select filters reset to default")
                onClose()
            },
        })
    }

    const active = hasActiveMediaFilter(mediaFilter)
    const selectedResolutions = parseCommaList(draft.resolutionsText).map(v => v.toLowerCase())
    const selectedGroups = parseCommaList(draft.releaseGroupsText).map(v => v.toLowerCase())
    const advancedCount = [
        selectedResolutions.length > 0,
        selectedGroups.length > 0,
        draft.includeTermsText.trim() !== "",
        draft.excludeTermsText.trim() !== "",
        draft.providers.length > 0,
        draft.batchPreference !== AUTOSELECT_INHERIT_VALUE,
        draft.multipleSubsPreference !== AUTOSELECT_INHERIT_VALUE,
        draft.bestReleasePreference !== AUTOSELECT_INHERIT_VALUE,
        draft.minSeedersText.trim() !== "",
        draft.minSize.trim() !== "",
        draft.maxSize.trim() !== "",
    ].filter(Boolean).length

    return (
        <form onSubmit={handleSubmit} className="space-y-4">
            <p className="text-sm text-[--muted]">
                Customize auto-select for this anime only. Fields left on Default inherit your global auto-select settings.
            </p>

            <div className="border rounded-[--radius] p-4 relative space-y-3">
                <div className="absolute -top-2.5 tracking-wide font-semibold uppercase text-xs left-4 bg-gray-950 px-2">
                    Audio & Dub
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                    <div className="space-y-1.5">
                        <label className="text-sm font-medium">Dub language</label>
                        <Select
                            value={draft.dubLanguage}
                            onValueChange={(value) => setDraft(prev => ({ ...prev, dubLanguage: value }))}
                            options={dubLanguageOptions}
                        />
                    </div>

                    <div className="space-y-1.5">
                        <label className="text-sm font-medium">Multi / Dual Audio</label>
                        <Select
                            value={draft.multipleAudioPreference}
                            onValueChange={(value) => setDraft(prev => ({ ...prev, multipleAudioPreference: value }))}
                            options={preferenceOptions(globalProfile?.multipleAudioPreference)}
                        />
                    </div>
                </div>

                <p className="text-xs text-[--muted]">
                    Matched from torrent titles (e.g. Dual Audio, Multi-Audio, English Dub, VF, Latino). Torrent providers do not expose embedded audio stream metadata before download.
                </p>
            </div>

            <div className="border rounded-[--radius] overflow-hidden">
                <button
                    type="button"
                    data-anime-autoselect-advanced-toggle
                    className="w-full flex items-center justify-between px-4 py-3 text-sm font-medium hover:bg-gray-900/60 transition-colors"
                    onClick={() => setShowAdvanced(prev => !prev)}
                >
                    <span className="flex items-center gap-2">
                        {showAdvanced ? <BiChevronDown className="text-lg" /> : <BiChevronRight className="text-lg" />}
                        <span>Release & quality overrides</span>
                    </span>
                    <span className="text-xs text-[--muted]">
                        {advancedCount > 0 ? `${advancedCount} active` : "Optional"}
                    </span>
                </button>

                {showAdvanced && (
                    <div className="p-4 pt-2 border-t space-y-3 max-h-[45vh] overflow-y-auto">
                        <div className="space-y-2">
                            <label className="text-sm font-medium">Resolutions (ordered, comma-separated)</label>
                            <div className="flex flex-wrap gap-1.5">
                                {["1080p", "720p", "480p"].map(res => (
                                    <Button
                                        key={res}
                                        type="button"
                                        size="xs"
                                        intent={selectedResolutions.includes(res.toLowerCase()) ? "primary-subtle" : "gray-subtle"}
                                        className="rounded-full"
                                        onClick={() => toggleCommaSuggestion("resolutionsText", res)}
                                    >
                                        {res}
                                    </Button>
                                ))}
                            </div>
                            <TextInput
                                value={draft.resolutionsText}
                                onValueChange={(value) => setDraft(prev => ({ ...prev, resolutionsText: value }))}
                                placeholder={globalProfile?.resolutions?.length ? `Default: ${globalProfile.resolutions.join(", ")}` : "e.g. 1080p, 720p"}
                            />
                        </div>

                        <div className="space-y-2">
                            <label className="text-sm font-medium">Release groups (ordered, comma-separated)</label>
                            <div className="flex flex-wrap gap-1.5">
                                {["SubsPlease", "Erai-raws", "EMBER", "Judas", "ToonsHub", "VARYG"].map(group => (
                                    <Button
                                        key={group}
                                        type="button"
                                        size="xs"
                                        intent={selectedGroups.includes(group.toLowerCase()) ? "primary-subtle" : "gray-subtle"}
                                        className="rounded-full"
                                        onClick={() => toggleCommaSuggestion("releaseGroupsText", group)}
                                    >
                                        {group}
                                    </Button>
                                ))}
                            </div>
                            <TextInput
                                value={draft.releaseGroupsText}
                                onValueChange={(value) => setDraft(prev => ({ ...prev, releaseGroupsText: value }))}
                                placeholder={globalProfile?.releaseGroups?.length ? `Default: ${globalProfile.releaseGroups.join(", ")}` : "e.g. EMBER, Judas, ToonsHub"}
                            />
                        </div>

                        <div className="space-y-1.5">
                            <label className="text-sm font-medium">Required terms</label>
                            <Textarea
                                size="sm"
                                value={draft.includeTermsText}
                                onValueChange={(value) => setDraft(prev => ({ ...prev, includeTermsText: value }))}
                                placeholder={"One requirement per line; commas act as OR\ne.g. Dual Audio, Multi-Audio"}
                            />
                        </div>

                        <div className="space-y-1.5">
                            <label className="text-sm font-medium">Exclude terms (comma-separated)</label>
                            <TextInput
                                value={draft.excludeTermsText}
                                onValueChange={(value) => setDraft(prev => ({ ...prev, excludeTermsText: value }))}
                                placeholder="e.g. CamRip, Hardsub"
                            />
                        </div>

                        {providerOptions.length > 0 && (
                            <div className="space-y-1.5">
                                <label className="text-sm font-medium">Providers (max 3)</label>
                                <Combobox
                                    multiple
                                    value={draft.providers}
                                    onValueChange={(values) => setDraft(prev => ({ ...prev, providers: values.slice(0, 3) }))}
                                    options={providerOptions}
                                    emptyMessage="No providers found"
                                    placeholder="Default (inherit global)"
                                />
                            </div>
                        )}

                        <Separator />

                        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                            <div className="space-y-1.5">
                                <label className="text-sm font-medium">Batches</label>
                                <Select
                                    value={draft.batchPreference}
                                    onValueChange={(value) => setDraft(prev => ({ ...prev, batchPreference: value }))}
                                    options={preferenceOptions(globalProfile?.batchPreference)}
                                />
                            </div>

                            <div className="space-y-1.5">
                                <label className="text-sm font-medium">Multiple Subtitles</label>
                                <Select
                                    value={draft.multipleSubsPreference}
                                    onValueChange={(value) => setDraft(prev => ({ ...prev, multipleSubsPreference: value }))}
                                    options={preferenceOptions(globalProfile?.multipleSubsPreference)}
                                />
                            </div>

                            <div className="space-y-1.5">
                                <label className="text-sm font-medium">Best Releases</label>
                                <Select
                                    value={draft.bestReleasePreference}
                                    onValueChange={(value) => setDraft(prev => ({ ...prev, bestReleasePreference: value }))}
                                    options={preferenceOptions(globalProfile?.bestReleasePreference, ["only"])}
                                />
                            </div>
                        </div>

                        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                            <div className="space-y-1.5">
                                <label className="text-sm font-medium">Min Seeders</label>
                                <TextInput
                                    type="number"
                                    min={0}
                                    value={draft.minSeedersText}
                                    onValueChange={(value) => setDraft(prev => ({ ...prev, minSeedersText: value }))}
                                    placeholder={globalProfile?.minSeeders ? `Default: ${globalProfile.minSeeders}` : "Default"}
                                />
                            </div>

                            <div className="space-y-1.5">
                                <label className="text-sm font-medium">Min Size</label>
                                <TextInput
                                    value={draft.minSize}
                                    onValueChange={(value) => setDraft(prev => ({ ...prev, minSize: value }))}
                                    placeholder={globalProfile?.minSize || "e.g. 100MB"}
                                />
                            </div>

                            <div className="space-y-1.5">
                                <label className="text-sm font-medium">Max Size</label>
                                <TextInput
                                    value={draft.maxSize}
                                    onValueChange={(value) => setDraft(prev => ({ ...prev, maxSize: value }))}
                                    placeholder={globalProfile?.maxSize || "e.g. 2GB"}
                                />
                            </div>
                        </div>
                    </div>
                )}
            </div>

            <div className="flex justify-between gap-2 pt-1">
                {active && (
                    <Button
                        type="button"
                        intent="alert-basic"
                        onClick={handleReset}
                        loading={deleting}
                    >
                        Reset to default
                    </Button>
                )}
                <div className="flex-1" />
                <Button
                    type="button"
                    intent="gray-subtle"
                    onClick={onClose}
                >
                    Cancel
                </Button>
                <Button
                    type="submit"
                    intent="success"
                    loading={saving}
                >
                    Save
                </Button>
            </div>
        </form>
    )
}
