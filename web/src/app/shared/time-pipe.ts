import { Pipe, PipeTransform } from '@angular/core';
import { TimePart, followsWords, formatTime, timeFormat } from './time-format';

/**
 * A time in the form the reader chose (R-UI-250), in a template: `{{ at | time }}`, `{{ at | time: 'date' }}`,
 * `{{ at | time: 'zoned' : 'UTC' }}`. A `stamp` after the template's words is given them, so that today's word is lower case after a word
 * and keeps its capital after a colon, in the reader's language (`{{ at | time: 'stamp' : undefined : next }}`, Q-UI-2419). Not pure,
 * because the form can change while the page stands (a save of the preferences, the installation's default read again); it keeps its last
 * answer and formats again only when the value, the part, the zone or the form changed, so a list of a hundred rows costs a comparison per
 * row and check.
 */
@Pipe({ name: 'time', pure: false })
export class TimePipe implements PipeTransform {
  private last: { value: unknown; part: TimePart; zone: string | undefined; format: string; text: string } | null = null;

  transform(value: string | number | Date | null | undefined, part: TimePart = 'datetime', zone?: string, after = ''): string {
    const format = timeFormat();
    const l = this.last;
    // A `stamp` says "Today" by the clock, which no input of the pipe carries: it is written anew at every check (a short label, never a
    // list's hundred rows).
    if (l && l.value === value && l.part === part && l.zone === zone && l.format === format && part !== 'stamp') return l.text;
    const text = formatTime(value, { part, zone, format, inSentence: followsWords(after) });
    this.last = { value, part, zone, format, text };
    return text;
  }
}
