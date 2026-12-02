import { describe, expect, it } from "vitest"
import { isContinuityWatchHistoryItemEnabled } from "./continuity.utils"

describe("isContinuityWatchHistoryItemEnabled", () => {
    it("returns a strict boolean false when serverStatus continuity flag is undefined", () => {
        expect(isContinuityWatchHistoryItemEnabled(undefined, undefined)).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(undefined, 212888)).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(null, 212888)).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(false, 212888)).toBe(false)
    })

    it("rejects missing or non-numeric media IDs even when continuity is enabled", () => {
        expect(isContinuityWatchHistoryItemEnabled(true, undefined)).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(true, null)).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(true, "")).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(true, "undefined")).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(true, "abc")).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(true, 0)).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(true, -5)).toBe(false)
        expect(isContinuityWatchHistoryItemEnabled(true, 1.5)).toBe(false)
    })

    it("enables only when continuity is true and mediaId is a positive integer", () => {
        expect(isContinuityWatchHistoryItemEnabled(true, 212888)).toBe(true)
        expect(isContinuityWatchHistoryItemEnabled(true, "212888")).toBe(true)
    })
})
