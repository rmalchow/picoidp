import { groupSecret, recoveryCodesText } from './mfa';

describe('recoveryCodesText', () => {
  it('lists every code on its own line', () => {
    const codes = ['k3m7p-x2r6q', 'abcde-fghij', '23456-7abcd'];
    expect(recoveryCodesText(codes).split('\n').filter(Boolean)).toEqual(codes);
  });
});

describe('groupSecret', () => {
  it('groups a secret in fours', () => {
    expect(groupSecret('JBSWY3DPEHPK3PXPJB')).toBe('JBSW Y3DP EHPK 3PXP JB');
  });
});
