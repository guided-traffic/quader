-- The one place to_tsquery is called: the definition of prefix_tsquery.
CREATE FUNCTION prefix_tsquery(query text) RETURNS tsquery
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
  SELECT to_tsquery('simple', query)
$$;
