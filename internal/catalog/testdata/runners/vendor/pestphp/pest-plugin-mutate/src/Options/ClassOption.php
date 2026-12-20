<?php

declare(strict_types=1);

namespace Pest\Mutate\Options;

use Symfony\Component\Console\Input\InputOption;

class ClassOption
{
    final public const ARGUMENT = 'class';

    public static function inputOption(): InputOption
    {
        return new InputOption(sprintf('--%s', self::ARGUMENT), null, InputOption::VALUE_REQUIRED | InputOption::VALUE_IS_ARRAY, '');
    }
}
