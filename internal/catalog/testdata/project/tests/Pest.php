<?php

/** @group documented */

uses(Tests\TestCase::class)->group('feature')->in('Feature');
pest()->extend(Tests\TestCase::class)->group('browser')->in('Browser');
