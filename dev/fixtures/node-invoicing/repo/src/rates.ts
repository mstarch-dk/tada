/** How often fetchRate tries before it gives up. */
export const MAX_ATTEMPTS = 3;

/** A failure that may go away by itself. */
export class UnavailableError extends Error {}

/**
 * Calls get until it succeeds, at most MAX_ATTEMPTS times. It retries only when
 * the error is an UnavailableError.
 */
export async function fetchRate(get: () => Promise<number>): Promise<number> {
  for (let attempt = 1; ; attempt++) {
    try {
      return await get();
    } catch (error) {
      if (!(error instanceof UnavailableError) || attempt === MAX_ATTEMPTS) {
        throw error;
      }
    }
  }
}
