package com.example.demo.config;

import com.example.demo.propertyclient.HttpPropertyClient;
import com.example.demo.propertyclient.PropertyClient;
import com.example.demo.propertyclient.PropertyClientProperties;
import org.springframework.boot.context.properties.EnableConfigurationProperties;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.http.client.SimpleClientHttpRequestFactory;
import org.springframework.web.client.RestClient;

/**
 * Cấu hình {@link PropertyClient} cho Property service internal API.
 *
 * <p>Bean được tạo vô điều kiện (chưa có feature flag trong giai đoạn này) và
 * hiện chưa được service/controller nào inject. Timeout đặt trên
 * {@link SimpleClientHttpRequestFactory} để áp dụng cho cả connect và read.</p>
 */
@Configuration
@EnableConfigurationProperties(PropertyClientProperties.class)
public class PropertyClientConfig {

    @Bean
    public PropertyClient propertyClient(RestClient.Builder restClientBuilder,
                                         PropertyClientProperties properties) {
        SimpleClientHttpRequestFactory requestFactory = new SimpleClientHttpRequestFactory();
        requestFactory.setConnectTimeout(properties.connectTimeout());
        requestFactory.setReadTimeout(properties.readTimeout());

        return new HttpPropertyClient(restClientBuilder.requestFactory(requestFactory), properties);
    }
}
