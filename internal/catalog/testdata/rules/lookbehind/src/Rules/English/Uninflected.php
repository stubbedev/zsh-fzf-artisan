<?php

namespace Doctrine\Inflector\Rules\English;

use Doctrine\Inflector\Rules\Pattern;

final class Uninflected
{
    public static function getPlural(): iterable
    {
        yield new Pattern('sheep');
    }
}
