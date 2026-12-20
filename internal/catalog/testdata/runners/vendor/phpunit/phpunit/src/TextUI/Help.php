<?php declare(strict_types=1);
namespace PHPUnit\TextUI;

final class Help
{
    private function elements(): array
    {
        $elements = [
            'Usage' => [
                ['text' => 'phpunit [options] <directory|file> ...'],
            ],
            'Configuration' => [
                ['arg' => '--bootstrap <file>', 'desc' => 'A PHP script that is included before the tests run'],
                ['arg' => '-c|--configuration <file>', 'desc' => 'Read configuration from XML file'],
                ['arg' => '-d <key[=value]>', 'desc' => 'Sets a php.ini value'],
            ],
            'Selection' => [
                ['arg' => '--testsuite <name>', 'desc' => 'Only run tests from the specified test suite(s)'],
                ['arg' => '--filter <pattern>', 'desc' => 'Filter which tests to run'],
            ],
            'Reporting' => [
                ['arg' => '--colors=<flag>', 'desc' => 'Use colors in output ("never", "auto" or "always")'],
                ['arg' => '--columns <n>', 'desc' => 'Number of columns to use for progress output'],
                ['arg' => '--columns max', 'desc' => 'Use maximum number of columns for progress output'],
                ['spacer' => ''],
            ],
        ];

        $elements['Miscellaneous'] = [
            ['arg' => '-h|--help', 'desc' => 'Prints this usage information'],
        ];

        return $elements;
    }
}
