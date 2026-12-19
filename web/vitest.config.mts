import { defineConfig } from 'vitest/config';
import { UNIT_TESTS, testWorkers } from './scripts/test-workers.mjs';

/**
 * The runner's settings of `npm test` and `make web-test` (the target `test` of angular.json): as many workers as the memory the run
 * may use holds (scripts/test-workers.mjs). `VITEST_MAX_WORKERS` still overrides the count for a single run.
 */
export default defineConfig({ test: { maxWorkers: testWorkers(UNIT_TESTS) } });
