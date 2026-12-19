<?php

namespace App\Actions;

abstract class BaseAction
{
    protected function inner(string $value): void
    {
        if ($value === 'bitbucket') {
            return;
        }
    }
}
