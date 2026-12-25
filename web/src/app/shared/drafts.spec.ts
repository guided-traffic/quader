import { TestBed } from '@angular/core/testing';
import { BrowserStorage } from '../core/storage';
import { DraftStore, addressText } from './drafts';

const KEY = (label: string): string => `-----BEGIN ${label}PRIVATE KEY-----\nMHcC`;

describe('DraftStore', () => {
  it('R-UI-043 no text of a form that holds a private key is stored or copied, wherever it stands; the others are', () => {
    const storage = TestBed.inject(BrowserStorage);
    storage.clear('session');
    const drafts = TestBed.inject(DraftStore);
    const form = {
      title: 'Release',
      note: KEY('EC '),
      hosts: ['a.example', KEY('ENCRYPTED ')],
      deep: { armored: KEY('PGP ').replace('KEY-----', 'KEY BLOCK-----'), end: 'MHcC\n-----END PRIVATE KEY-----' },
      about: 'the private key stays with the CA',
    };
    const want = { title: 'Release', note: '', hosts: ['a.example', ''], deep: { armored: '', end: '' }, about: 'the private key stays with the CA' };
    drafts.keep(form, 'x');
    expect(storage.entries('session').map(([, v]) => v).join()).not.toContain('MHcC');
    expect(drafts.take('x')).toEqual(want);
    drafts.track(() => form, { onDestroy: () => () => undefined } as never);
    expect(JSON.parse(drafts.snapshot()!)).toEqual(want);
  });

  it('R-UI-043 an address is kept without the user and the password in it', () => {
    expect(['https://u:hunter2@models.example/v1', 'u:hunter2@proxy.example:3128', 'https://models.example/v1/@scope', ' https://u@h'].map(addressText)).toEqual([
      'https://models.example/v1',
      'proxy.example:3128',
      'https://models.example/v1/@scope',
      ' https://h',
    ]);
  });
});
