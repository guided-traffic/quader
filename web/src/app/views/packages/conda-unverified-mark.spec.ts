import { TestBed } from '@angular/core/testing';
import { settle } from '../../testing/screen';
import { CondaUnverifiedMark } from './conda-unverified-mark';

// The mark of a conda file no index record confirmed (formats/conda.md R-CONDA-014, R-CONDA-022): its sentence by the repository's class.

describe('The mark of an unchecked conda file (R-CONDA-022)', () => {
  const tooltip = async (remote: boolean): Promise<string> => {
    TestBed.resetTestingModule();
    const fixture = TestBed.createComponent(CondaUnverifiedMark);
    fixture.componentRef.setInput('remote', remote);
    await settle(fixture);
    const mark = (fixture.nativeElement as HTMLElement).querySelector<HTMLElement>('[data-testid="conda-unverified"]')!;
    mark.dispatchEvent(new FocusEvent('focus'));
    mark.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await settle(fixture);
    return document.getElementById(mark.getAttribute('aria-describedby') ?? '')?.textContent?.trim() ?? '';
  };

  it("R-CONDA-022 speaks of the upstream's index in a remote, and of the remote it was copied from in a local repository", async () => {
    expect(await tooltip(true)).toContain("The upstream's index names no record of this file");
    expect(await tooltip(false)).toBe("Nothing confirmed this file's checksum when it was fetched. It was copied here from a remote repository.");
  });
});
