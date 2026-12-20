<?php

declare(strict_types=1);

namespace Pest\Plugins;

final readonly class Help
{
    private function getContent(): array
    {
        $content['Selection'] = [[
            'arg' => '--bail',
            'desc' => 'Stop execution upon first not-passed test',
        ], [
            'arg' => '--filter',
            'desc' => 'Pest wording that loses to the PHPUnit description',
        ], ...$content['Selection']];

        $content['Code Coverage'] = [[
            'arg' => '--coverage ',
            'desc' => 'Generate code coverage report and output to standard output',
        ], [
            'arg' => '--coverage --exactly',
            'desc' => 'Set the exact required coverage percentage, and fail if not met',
        ]];

        $content['Mutation Testing'] = [[
            'arg' => '--mutate ',
            'desc' => 'Runs mutation checks!, to understand the quality of your tests',
        ], [
            'arg' => '--mutate --class',
            'desc' => 'Generate mutations for the given class(es). E.g. --class=App\\\\Models',
        ]];

        return $content;
    }
}
