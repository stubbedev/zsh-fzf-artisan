<?php

namespace Doctrine\Inflector\Rules\English;

use Doctrine\Inflector\Rules\Pattern;
use Doctrine\Inflector\Rules\Substitution;
use Doctrine\Inflector\Rules\Transformation;
use Doctrine\Inflector\Rules\Word;

class Inflectible
{
    public static function getPlural(): iterable
    {
        yield new Transformation(new Pattern('(?<!regatt)a$'), 'ae');
    }

    public static function getIrregular(): iterable
    {
        yield new Substitution(new Word('ox'), new Word('oxen'));
    }
}
