import { describe, expect, it } from "vitest"
import {
    AUTOSELECT_DUB_ANY_VALUE,
    AUTOSELECT_INHERIT_VALUE,
    buildMediaFilterPayload,
    formatMediaFilterSummary,
    hasActiveMediaFilter,
    mediaFilterToDraft,
} from "./autoselect-filters"

describe("autoselect-filters", () => {
    it("treats empty or unset media filter as inactive", () => {
        expect(hasActiveMediaFilter(undefined)).toBe(false)
        expect(hasActiveMediaFilter({ dbId: 0, mediaId: 21 })).toBe(false)
        expect(formatMediaFilterSummary({ dbId: 0, mediaId: 21 })).toEqual([])
    })

    it("round-trips a per-anime filter through draft and payload", () => {
        const draft = mediaFilterToDraft({
            dbId: 4,
            mediaId: 16498,
            dubLanguage: "en",
            multipleAudioPreference: "only",
            resolutions: ["1080p", "720p"],
            releaseGroups: ["EMBER", "ToonsHub"],
            includeTerms: ["Dual Audio, Multi-Audio", "HEVC"],
            excludeTerms: ["CamRip"],
            minSeeders: 0,
            minSize: "200MB",
            maxSize: "3GB",
        })

        expect(draft.dubLanguage).toBe("en")
        expect(draft.multipleAudioPreference).toBe("only")
        expect(draft.minSeedersText).toBe("0")

        const payload = buildMediaFilterPayload(16498, 4, draft)
        expect(payload).toEqual({
            dbId: 4,
            mediaId: 16498,
            dubLanguage: "en",
            multipleAudioPreference: "only",
            multipleSubsPreference: undefined,
            batchPreference: undefined,
            bestReleasePreference: undefined,
            providers: [],
            resolutions: ["1080p", "720p"],
            releaseGroups: ["EMBER", "ToonsHub"],
            includeTerms: ["Dual Audio, Multi-Audio", "HEVC"],
            excludeTerms: ["CamRip"],
            minSeeders: 0,
            minSize: "200MB",
            maxSize: "3GB",
        })
        expect(hasActiveMediaFilter(payload)).toBe(true)
    })

    it("omits inherited fields when left as inherit sentinel", () => {
        const draft = mediaFilterToDraft({ dbId: 0, mediaId: 99 })
        expect(draft.dubLanguage).toBe(AUTOSELECT_INHERIT_VALUE)
        expect(draft.multipleAudioPreference).toBe(AUTOSELECT_INHERIT_VALUE)

        const payload = buildMediaFilterPayload(99, 0, draft)
        expect(hasActiveMediaFilter(payload)).toBe(false)
        expect(payload.dubLanguage).toBeUndefined()
        expect(payload.minSeeders).toBeUndefined()
    })

    it("formats clear summaries for dub language, multi-audio, and global override clearing", () => {
        expect(formatMediaFilterSummary({
            dbId: 1,
            mediaId: 10,
            dubLanguage: "en",
            multipleAudioPreference: "only",
        })).toEqual(["English dub", "Multi-Audio only"])

        expect(formatMediaFilterSummary({
            dbId: 2,
            mediaId: 11,
            dubLanguage: AUTOSELECT_DUB_ANY_VALUE,
        })).toEqual(["Any audio"])

        expect(formatMediaFilterSummary({
            dbId: 3,
            mediaId: 12,
            dubLanguage: "ja",
        })).toEqual(["Japanese audio"])
    })
})
