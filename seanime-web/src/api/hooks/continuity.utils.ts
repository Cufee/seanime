export function isContinuityWatchHistoryItemEnabled(
    enableWatchContinuity: boolean | null | undefined,
    mediaId: number | string | null | undefined,
): boolean {
    if (!enableWatchContinuity || mediaId == null || mediaId === "") {
        return false
    }
    const numericId = typeof mediaId === "number" ? mediaId : Number(mediaId)
    return Number.isInteger(numericId) && numericId > 0
}
