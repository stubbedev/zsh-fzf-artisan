<?php
uses()->group('pest-file');

it('adds numbers', function () {})->group('slow', 'math');
test('subtracts numbers', function () {})->skip()->group('feature');

describe('math', function () {
    it('multiplies', function () {});
    test('divides', function () {})->group('math');
})->group('math');

test('runs in a test case', function () {
    test()->assertTrue(true);
});
