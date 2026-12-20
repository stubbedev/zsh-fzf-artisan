<?php

declare(strict_types=1);

namespace Pest\Plugins;

use Symfony\Component\Console\Input\InputOption;

final class Coverage
{
    private const string COVERAGE_OPTION = 'coverage';

    private const string EXACTLY_OPTION = 'exactly';

    public function handleArguments(array $originals): array
    {
        $inputs = [];
        $inputs[] = new InputOption(self::COVERAGE_OPTION, null, InputOption::VALUE_NONE);
        $inputs[] = new InputOption(self::EXACTLY_OPTION, null, InputOption::VALUE_REQUIRED);

        return $inputs;
    }
}
