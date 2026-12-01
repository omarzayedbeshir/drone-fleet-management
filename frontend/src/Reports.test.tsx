import { expect, it } from 'vitest';
import { populatePrintDocument } from './Reports';

it('keeps Arabic data intact and treats arbitrary report text as text, not markup', () => {
  const doc = document.implementation.createHTMLDocument();
  populatePrintDocument(doc, {title:'Test',headers:['Name','Comment'],rows:[['طائرة القاهرة','<script>alert(1)</script>']]},'ar');
  expect(doc.documentElement.dir).toBe('rtl');
  expect(doc.body.textContent).toContain('طائرة القاهرة');
  expect(doc.body.textContent).toContain('<script>alert(1)</script>');
  expect(doc.querySelector('script')).toBeNull();
});
