import { SignatureImpact } from '../../api/signatures-api';
import { impactItems, impactQuestion } from './gate-words';

const impact = (artifacts: number, repositories: number, more: SignatureImpact['byRepository'] = []): SignatureImpact => ({
  artifacts,
  repositories,
  complete: true,
  bound: 'exact',
  byRepository: more,
  released: [],
  releasedCount: 0,
});

describe('the question of a signature change (R-SIG-071)', () => {
  it('R-SIG-071 one artifact and one repository are said in the singular, more in the plural', () => {
    expect(impactQuestion(impact(1, 1))).toBe('This change makes 1\u00a0artifact in 1\u00a0repository that serves only verified artifacts refused:');
    expect(impactQuestion({ ...impact(1, 1), bound: 'upper' })).toBe(
      'This change makes at most 1\u00a0artifact in 1\u00a0repository that serves only verified artifacts refused:',
    );
    expect(impactQuestion({ ...impact(1, 1), complete: false })).toBe(
      'This change makes at least 1\u00a0artifact in 1\u00a0repository that serves only verified artifacts refused:',
    );
    expect(impactQuestion(impact(132, 3))).toBe('This change makes 132\u00a0artifacts in 3\u00a0repositories that serve only verified artifacts refused:');
    expect(impactItems(impact(5, 2, [{ repository: 'web/docker-local', artifacts: 5 }]))).toEqual(['web/docker-local (5)', 'and 1\u00a0more repository']);
    expect(impactItems(impact(5, 3, [{ repository: 'web/docker-local', artifacts: 5 }]))).toEqual(['web/docker-local (5)', 'and 2\u00a0more repositories']);
  });
});
